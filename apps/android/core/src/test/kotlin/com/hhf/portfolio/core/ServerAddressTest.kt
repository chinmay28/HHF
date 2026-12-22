package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerAddressTest {
    private fun ok(input: String): String = ServerAddress.parse(input).getOrThrow().toString()

    private fun refused(input: String): String {
        val r = ServerAddress.parse(input)
        assertTrue("$input was accepted as ${r.getOrNull()}", r.isFailure)
        return r.exceptionOrNull()!!.message!!
    }

    @Test
    fun aBareAddressOnTheHomeNetworkIsHttpOnHhfsPort() {
        assertEquals("http://192.168.1.20:8127", ok("192.168.1.20"))
        assertEquals("http://nas:8127", ok("nas"))
        assertEquals("http://pi.local:8127", ok(" pi.local "))
        assertEquals("http://10.0.0.5:9000", ok("10.0.0.5:9000"))
        assertEquals("http://[fd00::1]:8127", ok("[fd00::1]"))
        assertEquals("http://100.101.102.103:8127", ok("100.101.102.103"))
    }

    @Test
    fun aBareNameOnTheInternetIsHttps() {
        assertEquals("https://hhf.example.com", ok("hhf.example.com"))
        assertEquals("https://hhf.example.com:8443", ok("hhf.example.com:8443"))
        assertEquals("https://hhf.example.com", ok("HHF.Example.com."))
    }

    @Test
    fun aSchemeSpelledOutIsKeptWithItsOwnPort() {
        assertEquals("http://nas", ok("http://nas"))
        assertEquals("http://nas:8127", ok("http://nas:8127"))
        assertEquals("https://nas", ok("https://nas"))
        assertEquals("https://hhf.example.com", ok("https://hhf.example.com"))
        assertEquals("https://192.168.1.20:8443", ok("HTTPS://192.168.1.20:8443"))
    }

    @Test
    fun pathQueryAndFragmentAreDropped() {
        assertEquals("https://hhf.example.com", ok("https://hhf.example.com/tax?year=2027#lots"))
        assertEquals("http://192.168.1.20:8127", ok("192.168.1.20/"))
    }

    @Test
    fun plainHttpToTheInternetIsRefused() {
        assertTrue(refused("http://hhf.example.com").contains("https"))
        assertTrue(refused("http://8.8.8.8:8127").contains("https"))
        assertTrue(refused("http://[2001:db8::1]").contains("https"))
    }

    @Test
    fun whatItPrintsIsReadBackTheSame() {
        for (typed in listOf("192.168.1.20", "nas", "hhf.example.com", "http://nas", "https://nas:8443", "[fd00::1]:9000")) {
            val once = ok(typed)
            assertEquals(typed, once, ok(once))
        }
    }

    @Test
    fun refusesWhatIsNotAServerAddress() {
        assertTrue(refused("").contains("Enter"))
        assertTrue(refused("   ").contains("Enter"))
        assertTrue(refused("ftp://nas").contains("http"))
        assertTrue(refused("https://me:secret@hhf.example.com").contains("password"))
        assertTrue(refused("me@nas").contains("password"))
        assertTrue(refused("two words").contains("not an address"))
        assertTrue(refused("http://").isNotEmpty())
        assertTrue(refused("nas:99999").contains("port"))
        assertTrue(refused("nas:0").contains("port"))
        assertTrue(refused("javascript:alert(1)").isNotEmpty())
        assertTrue(refused("my_nas").contains("not an address"))
        // Numbers a browser would read as some other address.
        for (typed in listOf("2130706433", "127.1", "http://0x7f.0.0.1", "0x7f000001", "256.1.1.1")) {
            assertTrue(typed, refused(typed).contains("not an address"))
        }
    }
}
