plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// The tracker that runs on the phone is the real `hhf` binary, built from
// this repository by the Go toolchain and packaged as a native library
// (libhhf.so), which is the one place Android lets an app keep a file it may
// execute.
//
//   -PhhfServer=false             build a thin client only, without Go
//   -PhhfServerAbis=arm64-v8a,x86_64
//                                 which ABIs get a server (x86_64 is for the
//                                 emulator); arm64-v8a by default
//   -PhhfGo=/path/to/go           the go command, if it is not on PATH
val repoRoot = rootProject.projectDir.resolve("../..").canonicalFile

apply(from = rootProject.file("version.gradle.kts"))
val hhfVersionName = extra["hhfVersionName"] as String
val hhfVersionCode = extra["hhfVersionCode"] as Int

val withServer = (findProperty("hhfServer") as String?) != "false"
val serverAbis = ((findProperty("hhfServerAbis") as String?) ?: "arm64-v8a")
    .split(',').map { it.trim() }.filter { it.isNotEmpty() }
val goCommand = (findProperty("hhfGo") as String?) ?: "go"

// The default jniLibs folder, which the repository's .gitignore leaves out.
val serverLibs = projectDir.resolve("src/main/jniLibs")

// GOOS=android where Go supports it without cgo (arm64), which keeps the
// binary inside Android's seccomp filter. The emulator's x86_64 has no
// cgo-free android port, so it gets a static linux binary instead; the server
// asks nothing of the system that the two do differently. 32-bit ARM is left
// out: its android port needs cgo, and with it the NDK.
data class GoTarget(val goos: String, val goarch: String)
val goTargets = mapOf(
    "arm64-v8a" to GoTarget("android", "arm64"),
    "x86_64" to GoTarget("linux", "amd64"),
)

// A release is signed only when the build is handed a keystore, through the
// environment (as a CI secret would be) or gradle properties:
//
//   ANDROID_KEYSTORE / -PhhfKeystore                    path to the keystore
//   ANDROID_KEYSTORE_PASSWORD / -PhhfKeystorePassword
//   ANDROID_KEY_ALIAS / -PhhfKeyAlias                   "hhf" if not given
//   ANDROID_KEY_PASSWORD / -PhhfKeyPassword             the keystore's if not given
//
// Without one the release APK is left unsigned, to be signed afterwards with
// apksigner; no keystore is ever made or kept here.
fun signingValue(env: String, property: String): String? =
    (System.getenv(env) ?: findProperty(property) as String?)?.takeIf { it.isNotEmpty() }

android {
    namespace = "com.hhf.portfolio"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.hhf.portfolio"
        // Android 10: scoped storage and MediaStore.Downloads, so saving a
        // file needs no storage permission.
        minSdk = 29
        targetSdk = 35
        versionCode = hhfVersionCode
        versionName = hhfVersionName
        buildConfigField("boolean", "HAS_SERVER", withServer.toString())
    }

    buildFeatures {
        buildConfig = true
    }

    signingConfigs {
        signingValue("ANDROID_KEYSTORE", "hhfKeystore")?.let { path ->
            create("release") {
                storeFile = file(path)
                storePassword = signingValue("ANDROID_KEYSTORE_PASSWORD", "hhfKeystorePassword")
                keyAlias = signingValue("ANDROID_KEY_ALIAS", "hhfKeyAlias") ?: "hhf"
                keyPassword = signingValue("ANDROID_KEY_PASSWORD", "hhfKeyPassword")
                    ?: signingValue("ANDROID_KEYSTORE_PASSWORD", "hhfKeystorePassword")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = signingConfigs.findByName("release")
        }
    }

    packaging {
        jniLibs {
            // Installed as a file on disk, not mapped from inside the APK:
            // the server is exec'd, not loaded.
            useLegacyPackaging = true
            // Already stripped by the Go linker (-s -w), and not a library
            // the NDK's strip would know what to do with.
            keepDebugSymbols += "**/libhhf.so"
            // A thin client must not pick up a server an earlier build left
            // in jniLibs, nor an ABI that was not asked for this time.
            if (!withServer) excludes += "lib/*/libhhf.so"
            else for (abi in goTargets.keys - serverAbis.toSet()) excludes += "lib/$abi/libhhf.so"
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    lint {
        // A finding fails the build rather than scrolling past.
        warningsAsErrors = true
        abortOnError = true
        disable += setOf(
            // Plain http is how the tracker runs on 127.0.0.1 and on a home
            // network, and a network security config cannot tell a private
            // address from a public one; core/ServerAddress does, and refuses
            // http anywhere else. See res/xml/network_security_config.xml.
            "InsecureBaseConfiguration",
            // Versions move on purpose, together with the project they were
            // taken from, not whenever lint notices a newer one.
            "GradleDependency",
            // The same goes for the Android version the app targets: it is
            // the one the app was built and tested against. Lint raises this
            // only when the build machine happens to have a newer platform
            // installed, so the same commit passed on one machine and failed
            // on another.
            "OldTargetApi",
        )
    }
}

if (withServer) {
    val buildAll = tasks.register("buildHhfServer") {
        description = "Builds hhf for every ABI that gets a server"
    }
    for (abi in serverAbis) {
        val target = goTargets[abi] ?: throw GradleException("no Go target for ABI $abi (known: ${goTargets.keys})")
        val out = serverLibs.resolve("$abi/libhhf.so")
        val task = tasks.register<Exec>("buildHhfServer-$abi") {
            description = "Builds hhf for $abi as libhhf.so"
            workingDir = repoRoot
            inputs.files(fileTree(repoRoot) {
                include("go.mod", "go.sum", "cmd/**", "internal/**", "docs/**")
                exclude("**/*_test.go")
            })
            // The server in the APK reports the version the APK does.
            inputs.property("version", hhfVersionName)
            inputs.property("target", "${target.goos}/${target.goarch}")
            outputs.file(out)
            environment("CGO_ENABLED", "0")
            environment("GOOS", target.goos)
            environment("GOARCH", target.goarch)
            commandLine(
                goCommand, "build", "-trimpath",
                "-ldflags=-s -w -X main.version=$hhfVersionName",
                "-o", out.absolutePath,
                "./cmd/hhf",
            )
        }
        buildAll.configure { dependsOn(task) }
    }
    // Before anything reads the source folders, the merging of jniLibs above all.
    tasks.named("preBuild") { dependsOn(buildAll) }
}

dependencies {
    implementation(project(":core"))
    implementation("androidx.core:core-ktx:1.13.1")
    implementation("androidx.activity:activity-ktx:1.9.3")
    implementation("androidx.appcompat:appcompat:1.7.0")
    implementation("androidx.webkit:webkit:1.12.1")
    implementation("com.google.android.material:material:1.12.0")
}

kotlin {
    compilerOptions {
        jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
    }
}
