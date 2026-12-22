import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("org.jetbrains.kotlin.jvm")
}

apply(from = rootProject.file("version.gradle.kts"))
val hhfVersionName = extra["hhfVersionName"] as String

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

dependencies {
    // Android ships org.json in the platform, so the app gets it for free;
    // only the JVM the tests run on needs the jar.
    compileOnly("org.json:json:20240303")
    testImplementation("org.json:json:20240303")
    testImplementation("junit:junit:4.13.2")
}

// ServerContractTest runs the real server, built for this machine, exactly as
// the app runs it on a phone: the same command line and environment, the same
// reading of its first line, the same health check and session cookie. That
// is the one test of what the two sides agreed on, so it runs whenever Go is
// here to build the server.
//
//   -PhhfServer=false     no Go on this machine: the contract test is skipped
//   -PhhfGo=/path/to/go   the go command, if it is not on PATH
val withServer = (findProperty("hhfServer") as String?) != "false"
val goCommand = (findProperty("hhfGo") as String?) ?: "go"
val repoRoot = rootProject.projectDir.resolve("../..").canonicalFile

if (withServer) {
    val hostServer = layout.buildDirectory.file("hostServer/hhf")
    val buildHostServer = tasks.register<Exec>("buildHostServer") {
        description = "Builds hhf for this machine, for the contract test"
        workingDir = repoRoot
        inputs.files(fileTree(repoRoot) {
            include("go.mod", "go.sum", "cmd/**", "internal/**", "docs/**")
            exclude("**/*_test.go")
        })
        inputs.property("version", hhfVersionName)
        outputs.file(hostServer)
        environment("CGO_ENABLED", "0")
        commandLine(
            goCommand, "build", "-trimpath",
            "-ldflags=-s -w -X main.version=$hhfVersionName",
            "-o", hostServer.get().asFile.absolutePath,
            "./cmd/hhf",
        )
    }
    tasks.test {
        dependsOn(buildHostServer)
        systemProperty("hhf.test.binary", hostServer.get().asFile.absolutePath)
        systemProperty("hhf.test.version", hhfVersionName)
    }
}

tasks.test {
    testLogging {
        events("failed", "skipped")
        showStandardStreams = false
    }
}
