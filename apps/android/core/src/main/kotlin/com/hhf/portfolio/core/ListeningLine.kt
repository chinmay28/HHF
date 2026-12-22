package com.hhf.portfolio.core

/** What the server said about itself as it started. */
data class Listening(val version: String, val origin: Origin)

/**
 * The first line `hhf serve` prints:
 *
 *     hhf 0.1.0 listening on http://127.0.0.1:8127
 *
 * It is the only place the app learns which port the server really got, which
 * matters when it was started with `--port 0` and the system chose one.
 */
object ListeningLine {
    private val pattern = Regex("""hhf (\S+) listening on (http://\S+)""")

    /**
     * The version and origin in [line], or null when the line is something
     * else — or names an address that is not on this phone, which the app
     * never asks for and so does not believe.
     */
    fun parse(line: String): Listening? {
        val m = pattern.matchEntire(line.trim()) ?: return null
        val origin = Origin.of(m.groupValues[2]) ?: return null
        if (!origin.loopback) return null
        return Listening(m.groupValues[1], origin)
    }
}
