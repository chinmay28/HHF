package com.hhf.portfolio.core

import java.net.URI
import java.util.Locale

/**
 * Reads what somebody typed into "server address" when the app is a client
 * of an `hhf serve` running elsewhere.
 *
 * Forgiving about spelling, firm about one thing: the password and the whole
 * record travel to this server, so it is reached over https unless it is on
 * the person's own network (see [Hosts.isPrivate]), where there is no
 * certificate to be had and plain http is how `hhf serve` runs.
 *
 *  - No scheme: `192.168.1.20` or `nas` means http on HHF's own port, 8127;
 *    `hhf.example.com` means https.
 *  - A scheme with no port means that scheme's usual port.
 *  - A path, query or fragment is dropped: the app opens the server's root.
 *  - A user name or password in the address is refused rather than dropped:
 *    keeping it would put a password in settings, and dropping it silently
 *    would surprise.
 */
object ServerAddress {
    fun parse(input: String): Result<Origin> {
        val text = input.trim()
        if (text.isEmpty()) return refuse("Enter the server's address.")
        if (text.any { it.isWhitespace() || it.isISOControl() }) return refuse("That is not an address: $text")

        val typedScheme = Regex("^([a-zA-Z][a-zA-Z0-9+.-]*)://").find(text)?.groupValues?.get(1)?.lowercase(Locale.ROOT)
        if (typedScheme != null && typedScheme != "http" && typedScheme != "https") {
            return refuse("The address must start with http:// or https://.")
        }
        // Parsed as http first only to pull the host out; the real scheme of
        // a bare address is chosen once the host is known.
        val uri = try {
            URI(if (typedScheme == null) "http://$text" else text)
        } catch (_: Exception) {
            return refuse("That is not an address: $text")
        }
        if (uri.rawUserInfo != null) return refuse("Leave the user name and password out of the address.")
        val host = uri.host?.removePrefix("[")?.removeSuffix("]")?.lowercase(Locale.ROOT)?.trimEnd('.')
        // No host, or what only looks like one: a bare number, a short-hand
        // address such as 127.1. A browser would guess at what those mean;
        // the app does not.
        if (host.isNullOrEmpty() || Hosts.looksNumeric(host)) return refuse("That is not an address the app can open: $text")
        if (uri.port == 0 || uri.port > 65535) return refuse("The port must be between 1 and 65535.")

        val private = Hosts.isPrivate(host)
        val scheme = typedScheme ?: if (private) "http" else "https"
        if (scheme == "http" && !private) {
            return refuse("Use https:// for a server on the internet. Plain http is accepted only on your own network.")
        }
        val port = when {
            uri.port > 0 -> uri.port
            scheme == "https" -> 443
            // "http://nas" spelled out in full means the usual http port;
            // only a bare host gets HHF's own.
            typedScheme == null -> Origin.DEFAULT_PORT
            else -> 80
        }
        return runCatching { Origin(scheme, host, port) }
    }

    private fun refuse(why: String): Result<Origin> = Result.failure(IllegalArgumentException(why))
}
