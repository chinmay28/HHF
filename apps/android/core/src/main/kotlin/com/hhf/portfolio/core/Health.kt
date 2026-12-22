package com.hhf.portfolio.core

import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URI

/**
 * Reading `GET /api/health`, which every HHF server answers without a
 * password: `{"ok":true,"app":"hhf","version":"0.1.0"}`.
 *
 * It is how the app knows the server on the phone is up, and how it tells an
 * HHF server from whatever else answers at an address somebody typed.
 */
object Health {
    /** The server's version when [body] is a healthy HHF server's answer, else null. */
    fun version(body: String): String? = try {
        val json = JSONObject(body)
        if (json.optBoolean("ok", false) && json.optString("app") == "hhf") {
            json.optString("version").ifBlank { "unknown" }
        } else {
            null
        }
    } catch (_: Exception) {
        null
    }

    /**
     * Asks the server at [origin] once. The version it reports, or null when
     * nothing answered, something other than HHF answered, or the answer was
     * a redirect: a server that sends its health check elsewhere is not the
     * one that was named.
     */
    fun probe(origin: Origin, connectTimeoutMs: Int = 1_000, readTimeoutMs: Int = 2_000): String? = try {
        val conn = URI(origin.url("/api/health")).toURL().openConnection() as HttpURLConnection
        conn.connectTimeout = connectTimeoutMs
        conn.readTimeout = readTimeoutMs
        conn.instanceFollowRedirects = false
        conn.setRequestProperty("Accept", "application/json")
        try {
            if (conn.responseCode == 200) {
                // A health answer is a few dozen bytes; anything long is not one.
                val body = conn.inputStream.use { it.readNBytes(MAX_BODY + 1) }
                if (body.size <= MAX_BODY) version(String(body, Charsets.UTF_8)) else null
            } else {
                null
            }
        } finally {
            conn.disconnect()
        }
    } catch (_: Exception) {
        null
    }

    /**
     * Calls [probe] until it reports a version or [timeoutMs] passes, sleeping
     * [intervalMs] between tries. [probe] returns null while the server is not
     * answering yet and should not throw. [stillWanted] lets a caller give up
     * early: the server died, or the screen was closed.
     */
    fun await(
        timeoutMs: Long,
        intervalMs: Long = 150,
        clock: () -> Long = System::currentTimeMillis,
        sleep: (Long) -> Unit = Thread::sleep,
        stillWanted: () -> Boolean = { true },
        probe: () -> String?,
    ): String? {
        val deadline = clock() + timeoutMs
        while (stillWanted()) {
            probe()?.let { return it }
            if (clock() >= deadline) return null
            sleep(intervalMs)
        }
        return null
    }

    private const val MAX_BODY = 4096
}
