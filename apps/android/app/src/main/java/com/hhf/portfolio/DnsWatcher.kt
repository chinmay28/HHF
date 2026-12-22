package com.hhf.portfolio

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network

/**
 * Knows the DNS servers of whichever network the phone is on, as it moves
 * between Wi-Fi and mobile data, and says when they change.
 *
 * The tracker on the phone is told them when it starts (HHF_DNS; see
 * core/DnsServers), because Android gives a Go program no other way to find
 * them. [onChange] is called on a system thread.
 */
class DnsWatcher(context: Context, private val onChange: () -> Unit) {
    private val cm = context.getSystemService(ConnectivityManager::class.java)

    /** The servers as the phone last reported them; empty with no network. */
    @Volatile
    var servers: List<String> = emptyList()
        private set

    private val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onLinkPropertiesChanged(network: Network, lp: LinkProperties) = update(lp)
        override fun onLost(network: Network) = update(null)
    }

    fun start() {
        servers = read(cm.activeNetwork?.let { cm.getLinkProperties(it) })
        cm.registerDefaultNetworkCallback(callback)
    }

    fun stop() {
        runCatching { cm.unregisterNetworkCallback(callback) }
    }

    private fun update(lp: LinkProperties?) {
        val now = read(lp)
        if (now != servers) {
            servers = now
            onChange()
        }
    }

    private fun read(lp: LinkProperties?): List<String> =
        lp?.dnsServers.orEmpty().mapNotNull { it.hostAddress }
}
