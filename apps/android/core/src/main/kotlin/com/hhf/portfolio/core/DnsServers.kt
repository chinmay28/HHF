package com.hhf.portfolio.core

/**
 * The DNS servers the server on the phone is told about.
 *
 * Android has no /etc/resolv.conf, so a Go program there asks 127.0.0.1 for
 * every name and gets no answer. The app knows the servers of the network
 * the phone is on and passes them in `HHF_DNS` (internal/hostenv), which the
 * server reads once, as it starts. So when the phone moves to a network with
 * different servers, the server has to be started again to hear of them:
 * [changed] says when.
 */
object DnsServers {
    /** Asked only while the phone names no servers at all, as some VPNs do not. */
    val FALLBACK = listOf("1.1.1.1", "8.8.8.8")

    /**
     * [servers] as the phone reports them, reduced to what the server can
     * use: bare addresses, each once, in the phone's order. Android writes an
     * address as "/192.168.1.1"; an IPv6 address with a scope ("fe80::1%wlan0")
     * is left out, because the server's resolver cannot dial one, and so is
     * anything else that is not spelled like an address.
     */
    fun clean(servers: List<String>): List<String> = servers
        .map { it.trim().substringAfterLast('/') }
        .filter { it.isNotEmpty() && it.all { c -> c in '0'..'9' || c in 'a'..'f' || c in 'A'..'F' || c == '.' || c == ':' } }
        .distinct()

    /** The servers to start with: the phone's own, or [FALLBACK] when it names none. */
    fun forLaunch(servers: List<String>): List<String> = clean(servers).ifEmpty { FALLBACK }

    /** The value of `HHF_DNS`: addresses separated by commas. */
    fun env(servers: List<String>): String = forLaunch(servers).joinToString(",")

    /**
     * Whether a server started with [launchedWith] should be started again
     * now that the phone reports [now]. Not while the phone reports nothing —
     * with no network there is nothing to look up, and the old servers are as
     * good as any when it comes back — and not for the same servers in a
     * different order.
     */
    fun changed(launchedWith: List<String>, now: List<String>): Boolean {
        val current = clean(now)
        return current.isNotEmpty() && current.toSet() != forLaunch(launchedWith).toSet()
    }
}
