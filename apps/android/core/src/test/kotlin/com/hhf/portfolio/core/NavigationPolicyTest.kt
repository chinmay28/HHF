package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Test

class NavigationPolicyTest {
    private val app = Origin.loopback(8127)
    private fun decide(url: String) = NavigationPolicy.decide(app, url)

    @Test
    fun theTrackersOwnPagesStayInTheApp() {
        assertEquals(Navigation.IN_APP, decide("http://127.0.0.1:8127/"))
        assertEquals(Navigation.IN_APP, decide("http://127.0.0.1:8127/tax?year=2027#lots"))
        assertEquals(Navigation.IN_APP, decide("http://127.0.0.1:8127/guide.pdf"))
        assertEquals(Navigation.IN_APP, decide("blob:http://127.0.0.1:8127/1f6e"))
        assertEquals(Navigation.IN_APP, decide("data:text/csv;base64,YQ=="))
        assertEquals(Navigation.IN_APP, decide("about:blank"))
    }

    @Test
    fun everythingElseOnTheWebGoesToTheBrowser() {
        assertEquals(Navigation.EXTERNAL, decide("https://finance.yahoo.com/quote/VTI"))
        assertEquals(Navigation.EXTERNAL, decide("http://127.0.0.1:8128/"))
        assertEquals(Navigation.EXTERNAL, decide("https://127.0.0.1:8127/"))
        assertEquals(Navigation.EXTERNAL, decide("http://localhost:8127/"))
        assertEquals(Navigation.EXTERNAL, decide("http://127.0.0.1:8127.evil.example/"))
        assertEquals(Navigation.EXTERNAL, decide("HTTPS://example.com"))
    }

    @Test
    fun otherAppsSchemesGoToThePhone() {
        assertEquals(Navigation.EXTERNAL, decide("mailto:someone@example.com"))
        assertEquals(Navigation.EXTERNAL, decide("tel:+15551234"))
        assertEquals(Navigation.EXTERNAL, decide("market://details?id=com.example"))
    }

    @Test
    fun schemesThatReachIntoThePhoneAreRefused() {
        for (url in listOf(
            "javascript:alert(1)", "JavaScript:alert(1)", "file:///data/data/com.hhf.portfolio/files/hhf.json",
            "content://com.hhf.portfolio.files/x", "intent://scan/#Intent;scheme=zxing;end", "android-app://com.example",
            "chrome://version", "about:config", "ws://127.0.0.1:8127/", "wss://example.com/",
            "", "no-scheme", "/relative", "1http://x", "we ird:thing",
        )) {
            assertEquals(url, Navigation.BLOCK, decide(url))
        }
    }

    @Test
    fun aRemoteServerIsJudgedTheSameWay() {
        val remote = Origin("https", "hhf.example.com", 443)
        assertEquals(Navigation.IN_APP, NavigationPolicy.decide(remote, "https://hhf.example.com/performance"))
        assertEquals(Navigation.EXTERNAL, NavigationPolicy.decide(remote, "http://hhf.example.com/performance"))
        assertEquals(Navigation.EXTERNAL, NavigationPolicy.decide(remote, "http://127.0.0.1:8127/"))
    }
}
