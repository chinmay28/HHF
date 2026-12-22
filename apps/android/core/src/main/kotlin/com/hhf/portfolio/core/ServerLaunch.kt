package com.hhf.portfolio.core

import java.io.File

/**
 * How the server on the phone is started: the command line and environment
 * of `hhf serve`, worked out from the app's own directories.
 *
 * Kept apart from starting it, so that what the server is told can be read,
 * and tested, without a phone.
 */
data class ServerLaunch(
    /** The hhf binary, packaged as libhhf.so so that Android installs it executable. */
    val binary: File,

    /** The record: one JSON file, private to the app. */
    val dataFile: File,

    /** The app's private files directory, which stands in for a home directory. */
    val homeDir: File,

    /** Private scratch space, which Android may clear. */
    val cacheDir: File,

    /** The port to ask for; [PortPolicy.ANY] lets the system choose. */
    val port: Int,

    /** The secret only the app knows; see [SessionSecret]. */
    val password: String,

    /** The DNS servers of the network the phone is on, as the phone reports them. */
    val dnsServers: List<String>,

    /**
     * Where the system keeps the certificate authorities it trusts, when
     * that is not where Go looks by itself; see [ANDROID_CERT_DIRS]. Empty
     * leaves Go to its own list.
     */
    val certDirs: List<String> = emptyList(),
) {
    init {
        require(port in 0..65535) { "port out of range" }
        require(password.isNotEmpty()) { "the server on the phone always has a password" }
    }

    /**
     * Always 127.0.0.1: only this phone can reach the server, and the server
     * in turn refuses any request that names another host. Fetching prices
     * from the internet stays on, which is the default.
     */
    fun command(): List<String> = listOf(
        binary.absolutePath,
        "serve",
        "--host", "127.0.0.1",
        "--port", port.toString(),
        "--data", dataFile.absolutePath,
    )

    /**
     * The password goes here and not on the command line, which any app can
     * read out of /proc; the environment is the process's own.
     */
    fun environment(): Map<String, String> = buildMap {
        put("HHF_PASSWORD", password)
        put("HHF_DNS", DnsServers.env(dnsServers))
        // Go looks here for a home directory and for temporary files; on
        // Android it would otherwise try places the app cannot write.
        put("HOME", homeDir.absolutePath)
        put("TMPDIR", cacheDir.absolutePath)
        // Read by Go's TLS code in place of its own list of directories.
        if (certDirs.isNotEmpty()) put("SSL_CERT_DIR", certDirs.joinToString(":"))
    }

    companion object {
        /**
         * Android's trusted certificate authorities, for checking the
         * certificate of the site prices are fetched from. Go's own list has
         * only the second directory, and only in a build for Android: the
         * first is where Android 14 and later keep the set that system
         * updates refresh, and the emulator's server is a plain Linux build
         * that would look in neither.
         */
        val ANDROID_CERT_DIRS = listOf("/apex/com.android.conscrypt/cacerts", "/system/etc/security/cacerts")
    }
}
