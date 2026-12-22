// The version the app is built as, and the server inside it with it. Applied
// from each module's build.gradle.kts, which reads two values back from
// `extra`:
//
//   hhfVersionName  0.1.0   what Settings, /api/health and the APK all say
//   hhfVersionCode  1000    Android's versionCode, which must grow with every
//                           release for one APK to install over the last
//
// A release changes DEFAULT_NAME below, or stamps the build from outside with
// -PhhfVersionName=1.2.3 (and -PhhfVersionCode=N to choose the code as well).
// Left to itself the code is worked out from the name, so that the two cannot
// drift apart: MAJOR.MINOR.PATCH becomes MAJOR * 1 000 000 + MINOR * 1 000 +
// PATCH. A name that is not three numbers gets code 1.

val DEFAULT_NAME = "0.1.0"

fun stamped(name: String): String? = (findProperty(name) as String?)?.trim()?.takeIf { it.isNotEmpty() }

val versionName = stamped("hhfVersionName") ?: DEFAULT_NAME

// The name goes onto the Go linker's command line (-X main.version=...),
// where a space or a quote would end the argument early.
if (!Regex("[0-9A-Za-z][0-9A-Za-z.+_-]*").matches(versionName)) {
    throw GradleException("hhfVersionName must be letters, digits and . + _ - only, not \"$versionName\"")
}

fun codeFor(name: String): Int {
    val m = Regex("""v?(\d{1,3})\.(\d{1,3})\.(\d{1,3})(?:[-+].*)?""").matchEntire(name) ?: return 1
    val (major, minor, patch) = m.destructured
    return major.toInt() * 1_000_000 + minor.toInt() * 1_000 + patch.toInt()
}

val versionCode = stamped("hhfVersionCode")?.let {
    it.toIntOrNull() ?: throw GradleException("hhfVersionCode must be a whole number, not \"$it\"")
} ?: codeFor(versionName)

extra["hhfVersionName"] = versionName
extra["hhfVersionCode"] = versionCode.coerceAtLeast(1)
