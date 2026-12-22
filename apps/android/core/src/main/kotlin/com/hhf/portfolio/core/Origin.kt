package com.hhf.portfolio.core

import java.net.URI
import java.util.Locale

/**
 * Where an HHF server is: a scheme, a host and a port, and nothing else.
 *
 * Everything the app trusts is keyed on this. The web view shows only this
 * origin, the bridge to native code answers only it, and the session cookie
 * is handed to a download only when the download is on it.
 */
data class Origin(val scheme: String, val host: String, val port: Int) {

    init {
        require(scheme == "http" || scheme == "https") { "scheme must be http or https" }
        require(host.isNotEmpty()) { "host must not be empty" }
        require(port in 1..65535) { "port out of range" }
    }

    val secure: Boolean get() = scheme == "https"

    /** Whether this is a server on the phone itself. */
    val loopback: Boolean get() = Hosts.isLoopback(host)

    /** The host as it goes into a URL: an IPv6 literal in brackets. */
    private val urlHost: String get() = if (host.contains(':')) "[$host]" else host

    /** "https://hhf.example.com" or "http://192.168.1.20:8127", with no trailing slash. */
    override fun toString(): String {
        val defaultPort = if (secure) 443 else 80
        return if (port == defaultPort) "$scheme://$urlHost" else "$scheme://$urlHost:$port"
    }

    /**
     * The origin with its port always spelled out, "https://hhf.example.com:443":
     * how a web view is told which pages a rule is for. Without the port such
     * a rule would cover every port on the host.
     */
    val withPort: String get() = "$scheme://$urlHost:$port"

    /** The address of [path] on this origin. */
    fun url(path: String = "/"): String = toString() + (if (path.startsWith("/")) path else "/$path")

    /** Whether [url] is on this origin: same scheme, host and port. */
    fun contains(url: String): Boolean = of(url) == this

    companion object {
        /** The port `hhf serve` listens on unless told otherwise. */
        const val DEFAULT_PORT = 8127

        /** The server on this phone, reachable only from it. */
        fun loopback(port: Int): Origin = Origin("http", "127.0.0.1", port)

        /** The origin of a full URL, or null when it is not http(s) or names no host. */
        fun of(url: String): Origin? = try {
            val uri = URI(url.trim())
            val scheme = uri.scheme?.lowercase(Locale.ROOT)
            val host = uri.host?.removePrefix("[")?.removeSuffix("]")?.lowercase(Locale.ROOT)
            if ((scheme != "http" && scheme != "https") || host.isNullOrEmpty() || uri.rawUserInfo != null) {
                null
            } else {
                val port = if (uri.port > 0) uri.port else if (scheme == "https") 443 else 80
                Origin(scheme, host, port)
            }
        } catch (_: Exception) {
            null
        }
    }
}
