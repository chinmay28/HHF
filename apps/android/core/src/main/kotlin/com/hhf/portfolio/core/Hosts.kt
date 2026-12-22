package com.hhf.portfolio.core

import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.util.Locale

/**
 * What kind of place a host name or address points at, judged from its
 * spelling alone. Nothing here asks DNS: the answer has to be the same with
 * no network, and must not depend on what a resolver chooses to say.
 */
object Hosts {
    /** Names that only mean something inside a home or office network. */
    private val privateSuffixes = listOf(".local", ".lan", ".home.arpa", ".internal", ".localhost")

    /** This machine itself: `localhost`, 127.0.0.0/8 or ::1. */
    fun isLoopback(host: String): Boolean {
        val h = normal(host)
        if (h == "localhost" || h.endsWith(".localhost")) return true
        ipv4(h)?.let { return it[0] == 127 }
        return ipv6(h)?.isLoopbackAddress == true
    }

    /**
     * On this machine or on a private network, where a server has no way to
     * get a certificate and plain http is what there is: loopback, the
     * private and link-local address ranges (the carrier-grade range that
     * mesh VPNs hand out included), and names that resolve only at home — a
     * single label such as `nas`, or one ending in `.local`, `.lan`,
     * `.home.arpa` or `.internal`.
     */
    fun isPrivate(host: String): Boolean {
        val h = normal(host)
        if (h.isEmpty()) return false
        if (isLoopback(h)) return true
        ipv4(h)?.let { (a, b) ->
            return a == 10 ||
                (a == 172 && b in 16..31) ||
                (a == 192 && b == 168) ||
                (a == 169 && b == 254) ||
                (a == 100 && b in 64..127)
        }
        if (h.contains(':')) {
            val bytes = ipv6(h)?.address ?: return false
            val first = bytes[0].toInt() and 0xff
            val second = bytes[1].toInt() and 0xff
            // fc00::/7 is the unique local range, fe80::/10 link-local.
            return (first and 0xfe) == 0xfc || (first == 0xfe && (second and 0xc0) == 0x80)
        }
        if (looksNumeric(h)) return false
        return !h.contains('.') || privateSuffixes.any { h.endsWith(it) }
    }

    /**
     * Whether [host] is spelled like a number but is not a plain dotted
     * address: `2130706433`, `0x7f.1`, `127.1`. A browser reads those as
     * addresses in ways a person would not guess, so they are never taken
     * for a name on the home network, and never accepted as an address.
     */
    fun looksNumeric(host: String): Boolean {
        val h = normal(host)
        if (h.contains(':') || ipv4(h) != null) return false
        val last = h.substringAfterLast('.')
        return last.isNotEmpty() && (last.all { it.isDigit() } || last.startsWith("0x"))
    }

    private fun normal(host: String): String =
        host.trim().removePrefix("[").removeSuffix("]").lowercase(Locale.ROOT).trimEnd('.')

    /** The four numbers of a dotted address, or null when [host] is not one. */
    private fun ipv4(host: String): List<Int>? {
        val parts = host.split('.')
        if (parts.size != 4) return null
        return parts.map { p ->
            if (p.isEmpty() || p.length > 3 || !p.all { it.isDigit() }) return null
            p.toInt().also { if (it > 255) return null }
        }
    }

    /**
     * An IPv6 literal, read without a lookup: a host with a colon in it can
     * only be a literal, which is all InetAddress is ever handed here.
     */
    private fun ipv6(host: String): InetAddress? {
        // Hex digits, colons and dots only: anything else InetAddress might
        // take for a name and go and look up.
        if (!host.contains(':') || !host.all { it in '0'..'9' || it in 'a'..'f' || it == ':' || it == '.' }) return null
        return try {
            when (val a = InetAddress.getByName(host)) {
                is Inet6Address -> a
                // "::ffff:192.168.1.2" comes back as the IPv4 address inside it.
                is Inet4Address -> null
                else -> null
            }
        } catch (_: Exception) {
            null
        }
    }
}
