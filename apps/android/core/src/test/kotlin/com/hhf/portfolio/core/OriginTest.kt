package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class OriginTest {
    @Test
    fun printsWithoutTheSchemesOwnPort() {
        assertEquals("https://hhf.example.com", Origin("https", "hhf.example.com", 443).toString())
        assertEquals("http://nas", Origin("http", "nas", 80).toString())
        assertEquals("http://127.0.0.1:8127", Origin.loopback(8127).toString())
        assertEquals("https://hhf.example.com:8443", Origin("https", "hhf.example.com", 8443).toString())
        assertEquals("http://[fd00::1]:8127", Origin("http", "fd00::1", 8127).toString())
    }

    @Test
    fun aRuleAlwaysNamesThePort() {
        assertEquals("https://hhf.example.com:443", Origin("https", "hhf.example.com", 443).withPort)
        assertEquals("http://nas:80", Origin("http", "nas", 80).withPort)
        assertEquals("http://127.0.0.1:8127", Origin.loopback(8127).withPort)
        assertEquals("http://[fd00::1]:8127", Origin("http", "fd00::1", 8127).withPort)
    }

    @Test
    fun buildsAddressesOnItself() {
        val o = Origin.loopback(8127)
        assertEquals("http://127.0.0.1:8127/", o.url())
        assertEquals("http://127.0.0.1:8127/api/health", o.url("/api/health"))
        assertEquals("http://127.0.0.1:8127/guide.pdf", o.url("guide.pdf"))
    }

    @Test
    fun containsOnlyItsOwnSchemeHostAndPort() {
        val o = Origin.loopback(8127)
        assertTrue(o.contains("http://127.0.0.1:8127/"))
        assertTrue(o.contains("http://127.0.0.1:8127/api/backup?x=1#top"))
        assertTrue(o.contains("HTTP://127.0.0.1:8127"))
        assertFalse(o.contains("http://127.0.0.1:8128/"))
        assertFalse(o.contains("https://127.0.0.1:8127/"))
        assertFalse(o.contains("http://localhost:8127/"))
        assertFalse(o.contains("http://127.0.0.1.evil.example:8127/"))
        assertFalse(o.contains("http://127.0.0.1:8127@evil.example/"))
        assertFalse(o.contains("http://evil.example/http://127.0.0.1:8127/"))
        assertFalse(o.contains("blob:http://127.0.0.1:8127/abc"))
        assertFalse(o.contains("not a url"))
        assertTrue(Origin("https", "hhf.example.com", 443).contains("https://HHF.example.com/x"))
    }

    @Test
    fun readsTheOriginOfAnAddress() {
        assertEquals(Origin("https", "example.com", 443), Origin.of("https://example.com/a/b"))
        assertEquals(Origin("http", "example.com", 80), Origin.of("http://example.com"))
        assertEquals(Origin("http", "fd00::1", 8127), Origin.of("http://[fd00::1]:8127/"))
        assertNull(Origin.of("ftp://example.com"))
        assertNull(Origin.of("mailto:someone@example.com"))
        assertNull(Origin.of("https://user:pw@example.com/"))
        assertNull(Origin.of("/relative"))
        assertNull(Origin.of(""))
    }

    @Test
    fun knowsWhenItIsThePhoneItself() {
        assertTrue(Origin.loopback(8127).loopback)
        assertTrue(Origin("http", "localhost", 8127).loopback)
        assertFalse(Origin("http", "192.168.1.20", 8127).loopback)
    }

    @Test
    fun refusesWhatIsNotAnOrigin() {
        assertThrows(IllegalArgumentException::class.java) { Origin("ftp", "example.com", 21) }
        assertThrows(IllegalArgumentException::class.java) { Origin("http", "", 80) }
        assertThrows(IllegalArgumentException::class.java) { Origin("http", "example.com", 0) }
        assertThrows(IllegalArgumentException::class.java) { Origin("http", "example.com", 65536) }
    }
}
