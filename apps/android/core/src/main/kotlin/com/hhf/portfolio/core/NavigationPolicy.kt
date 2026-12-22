package com.hhf.portfolio.core

import java.util.Locale

/** What the web view does with an address it was asked to open. */
enum class Navigation {
    /** Open it in the app: the tracker's own pages. */
    IN_APP,

    /** Hand it to the phone: a link to another site, mailto:, tel:. */
    EXTERNAL,

    /** Refuse it: schemes a page has no business sending the app to. */
    BLOCK,
}

/**
 * Decides where each navigation goes, so that the web view only ever shows
 * the tracker. Anything else on the web opens in the phone's browser, where
 * it has an address bar and the person's own sign-ins, and where it cannot
 * reach the bridge to the app.
 */
object NavigationPolicy {

    /** Schemes that reach into the phone rather than out to an app. */
    private val refused = setOf("javascript", "file", "content", "intent", "android-app", "chrome", "about", "ws", "wss")

    fun decide(app: Origin, url: String): Navigation {
        val scheme = url.substringBefore(':', "").lowercase(Locale.ROOT)
        return when {
            scheme == "http" || scheme == "https" -> if (app.contains(url)) Navigation.IN_APP else Navigation.EXTERNAL
            // What the page makes for itself, and the blank page a window starts on.
            scheme == "blob" || scheme == "data" || url == "about:blank" -> Navigation.IN_APP
            scheme.isEmpty() || scheme in refused || !Regex("[a-z][a-z0-9+.-]*").matches(scheme) -> Navigation.BLOCK
            // mailto:, tel:, and any other app's own scheme; the phone offers
            // it only to apps that take links from a browser.
            else -> Navigation.EXTERNAL
        }
    }
}
