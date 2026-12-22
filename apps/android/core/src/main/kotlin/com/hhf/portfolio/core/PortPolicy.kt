package com.hhf.portfolio.core

import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket

/**
 * Which port the server on the phone is given.
 *
 * The same one every time, as far as possible: a web view keeps a page's
 * saved state — local storage, the service worker — per origin, and the port
 * is part of the origin, so a server that moved would look like a new site
 * with nothing saved. HHF's own port first; if another app holds it, the next
 * ones in order, which lands on the same port run after run for as long as
 * the same app is in the way; and only when all of those are taken, whatever
 * the system hands out.
 */
object PortPolicy {
    const val PREFERRED = Origin.DEFAULT_PORT

    /** How many ports from [PREFERRED] up are tried before leaving it to the system. */
    const val TRIES = 10

    /** `--port 0`: the system picks a free port, and the server says which. */
    const val ANY = 0

    /** The ports to try, in order. */
    fun candidates(preferred: Int = PREFERRED, tries: Int = TRIES): List<Int> =
        (preferred until preferred + tries).filter { it in 1..65535 }

    /** The first candidate [isFree] accepts, else [ANY]. */
    fun choose(preferred: Int = PREFERRED, tries: Int = TRIES, isFree: (Int) -> Boolean = ::isFree): Int =
        candidates(preferred, tries).firstOrNull(isFree) ?: ANY

    /**
     * Whether nothing is listening on 127.0.0.1:[port] right now, found out
     * by listening there for a moment. Another program can still take the
     * port before the server does; the server then fails to start and is
     * started again, which asks this again.
     */
    fun isFree(port: Int): Boolean = try {
        ServerSocket().use { s ->
            // As the server itself binds: a port whose last owner has only
            // just closed it counts as free.
            s.reuseAddress = true
            s.bind(InetSocketAddress(InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1)), port))
        }
        true
    } catch (_: Exception) {
        false
    }
}
