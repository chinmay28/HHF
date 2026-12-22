package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Test
import java.io.File

class ServerLaunchTest {
    private val files = File("/data/user/0/com.hhf.portfolio/files")
    private val secret = "0123456789abcdef".repeat(4)

    private fun launch(port: Int = 8127, dns: List<String> = listOf("/192.168.1.1", "/8.8.8.8")) = ServerLaunch(
        binary = File("/data/app/com.hhf.portfolio/lib/arm64/libhhf.so"),
        dataFile = File(files, "hhf.json"),
        homeDir = files,
        cacheDir = File("/data/user/0/com.hhf.portfolio/cache/hhf"),
        port = port,
        password = secret,
        dnsServers = dns,
    )

    @Test
    fun theCommandLineIsServeOnLoopbackWithTheAppsDataFile() {
        assertEquals(
            listOf(
                "/data/app/com.hhf.portfolio/lib/arm64/libhhf.so",
                "serve",
                "--host", "127.0.0.1",
                "--port", "8127",
                "--data", "/data/user/0/com.hhf.portfolio/files/hhf.json",
            ),
            launch().command(),
        )
        assertEquals("0", launch(port = PortPolicy.ANY).command().let { it[it.indexOf("--port") + 1] })
    }

    @Test
    fun pricesAreStillFetched() {
        assertFalse(launch().command().contains("--no-fetch"))
        assertFalse(launch().environment().containsKey("HHF_NO_FETCH"))
    }

    @Test
    fun thePasswordIsInTheEnvironmentAndNowhereOnTheCommandLine() {
        assertEquals(secret, launch().environment()["HHF_PASSWORD"])
        assertFalse(launch().command().any { it.contains(secret) })
        assertFalse(launch().command().contains("--password-file"))
    }

    @Test
    fun theEnvironmentIsExactlyWhatTheServerReads() {
        assertEquals(
            mapOf(
                "HHF_PASSWORD" to secret,
                "HHF_DNS" to "192.168.1.1,8.8.8.8",
                "HOME" to "/data/user/0/com.hhf.portfolio/files",
                "TMPDIR" to "/data/user/0/com.hhf.portfolio/cache/hhf",
            ),
            launch().environment(),
        )
        assertEquals("1.1.1.1,8.8.8.8", launch(dns = emptyList()).environment()["HHF_DNS"])
    }

    @Test
    fun androidsCertificateDirectoriesAreNamedWhenGiven() {
        assertFalse(launch().environment().containsKey("SSL_CERT_DIR"))
        assertEquals(
            "/apex/com.android.conscrypt/cacerts:/system/etc/security/cacerts",
            launch().copy(certDirs = ServerLaunch.ANDROID_CERT_DIRS).environment()["SSL_CERT_DIR"],
        )
        // Nothing else changes for it.
        assertEquals(
            launch().environment(),
            launch().copy(certDirs = ServerLaunch.ANDROID_CERT_DIRS).environment() - "SSL_CERT_DIR",
        )
    }

    @Test
    fun aServerWithoutAPasswordOrAPortIsNotStarted() {
        assertThrows(IllegalArgumentException::class.java) { launch().copy(password = "") }
        assertThrows(IllegalArgumentException::class.java) { launch(port = -1) }
        assertThrows(IllegalArgumentException::class.java) { launch(port = 65536) }
    }
}
