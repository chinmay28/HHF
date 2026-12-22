package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.concurrent.thread

class HealthTest {
    @Test
    fun readsAHealthyHhfServersVersion() {
        assertEquals("0.1.0", Health.version("""{"ok":true,"app":"hhf","version":"0.1.0"}"""))
        assertEquals("dev", Health.version("{\"ok\":true,\"app\":\"hhf\",\"version\":\"dev\"}\n"))
        assertEquals("unknown", Health.version("""{"ok":true,"app":"hhf"}"""))
        assertEquals("unknown", Health.version("""{"ok":true,"app":"hhf","version":""}"""))
    }

    @Test
    fun anythingElseIsNotAnHhfServer() {
        assertNull(Health.version("""{"ok":false,"app":"hhf","version":"0.1.0"}"""))
        assertNull(Health.version("""{"app":"hhf","version":"0.1.0"}"""))
        assertNull(Health.version("""{"ok":true,"version":"0.1.0"}"""))
        assertNull(Health.version("""{"ok":true,"app":"sand","version":"0.1.0"}"""))
        assertNull(Health.version("""{"ok":true,"app":"HHF","version":"0.1.0"}"""))
        assertNull(Health.version("""{"status":"ok","version":"v2026.11.1"}"""))
        assertNull(Health.version("<!doctype html><title>Router</title>"))
        assertNull(Health.version("[true]"))
        assertNull(Health.version(""))
    }

    @Test
    fun awaitReturnsAsSoonAsTheServerAnswers() {
        var now = 0L
        var calls = 0
        val v = Health.await(timeoutMs = 1_000, intervalMs = 100, clock = { now }, sleep = { now += it }) {
            if (++calls == 3) "0.1.0" else null
        }
        assertEquals("0.1.0", v)
        assertEquals(3, calls)
        assertEquals(200L, now)
    }

    @Test
    fun awaitGivesUpAtTheDeadline() {
        var now = 0L
        var calls = 0
        assertNull(Health.await(timeoutMs = 300, intervalMs = 100, clock = { now }, sleep = { now += it }) { calls++; null })
        assertEquals(4, calls)
    }

    @Test
    fun awaitStopsWhenNoLongerWanted() {
        var calls = 0
        assertNull(Health.await(timeoutMs = 10_000, sleep = {}, stillWanted = { calls < 2 }) { calls++; null })
        assertEquals(2, calls)
    }

    /** A one-answer HTTP server on loopback, so [Health.probe] is tested over a real socket. */
    private fun answering(response: String, test: (Origin) -> Unit) {
        ServerSocket(0, 1, InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))).use { server ->
            val t = thread {
                runCatching {
                    server.accept().use { s ->
                        val input = s.getInputStream().bufferedReader()
                        while (input.readLine().orEmpty().isNotEmpty()) Unit
                        s.getOutputStream().apply { write(response.toByteArray()); flush() }
                    }
                }
            }
            test(Origin.loopback(server.localPort))
            server.close()
            t.join(2_000)
        }
    }

    private fun http(status: String, body: String, extra: String = "") =
        "HTTP/1.1 $status\r\nContent-Type: application/json\r\nContent-Length: ${body.toByteArray().size}\r\nConnection: close\r\n$extra\r\n$body"

    @Test
    fun probeAsksTheServerItself() {
        answering(http("200 OK", """{"ok":true,"app":"hhf","version":"1.2.3"}""")) { assertEquals("1.2.3", Health.probe(it)) }
    }

    @Test
    fun probeBelievesOnlyAPlainOkFromHhf() {
        answering(http("200 OK", """{"ok":true,"app":"other"}""")) { assertNull(Health.probe(it)) }
        answering(http("401 Unauthorized", """{"ok":true,"app":"hhf","version":"1"}""")) { assertNull(Health.probe(it)) }
        answering(http("302 Found", "", "Location: http://127.0.0.1:1/api/health\r\n")) { assertNull(Health.probe(it)) }
        answering(http("200 OK", "x".repeat(10_000))) { assertNull(Health.probe(it)) }
    }

    @Test
    fun probeOfNothingIsNull() {
        val port = ServerSocket(0).use { it.localPort }
        assertNull(Health.probe(Origin.loopback(port), connectTimeoutMs = 300, readTimeoutMs = 300))
    }
}
