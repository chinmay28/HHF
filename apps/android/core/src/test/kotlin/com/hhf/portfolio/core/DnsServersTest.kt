package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DnsServersTest {
    @Test
    fun cleansWhatThePhoneReports() {
        assertEquals(
            listOf("192.168.1.1", "2001:4860:4860::8888", "8.8.8.8"),
            DnsServers.clean(listOf("/192.168.1.1", " 2001:4860:4860::8888 ", "192.168.1.1", "", "8.8.8.8")),
        )
        // A scoped address is no use to the server's resolver.
        assertEquals(listOf("10.0.0.1"), DnsServers.clean(listOf("fe80::1%wlan0", "10.0.0.1")))
        // Nothing that could break out of a comma-separated list.
        assertEquals(emptyList<String>(), DnsServers.clean(listOf("1.1.1.1,evil", "a b", "x=y", "dns.example", "router")))
        // Android's "hostname/address" form keeps the address.
        assertEquals(listOf("192.168.1.1"), DnsServers.clean(listOf("router.lan/192.168.1.1")))
    }

    @Test
    fun theEnvironmentValueIsCommaSeparated() {
        assertEquals("192.168.1.1,8.8.4.4", DnsServers.env(listOf("/192.168.1.1", "/8.8.4.4")))
        assertEquals("fd00::53", DnsServers.env(listOf("fd00::53")))
    }

    @Test
    fun publicResolversOnlyWhenThePhoneNamesNone() {
        assertEquals("1.1.1.1,8.8.8.8", DnsServers.env(emptyList()))
        assertEquals("1.1.1.1,8.8.8.8", DnsServers.env(listOf("fe80::1%rmnet0")))
        assertEquals(listOf("10.0.0.1"), DnsServers.forLaunch(listOf("10.0.0.1")))
    }

    @Test
    fun aNewNetworksServersMeanARestart() {
        val wifi = listOf("/192.168.1.1")
        val mobile = listOf("/10.20.30.40", "/10.20.30.41")
        assertTrue(DnsServers.changed(wifi, mobile))
        assertTrue(DnsServers.changed(mobile, wifi))
        // Started with no network, on the public resolvers; now there is one.
        assertTrue(DnsServers.changed(emptyList(), wifi))
        // One server more or fewer is a change too.
        assertTrue(DnsServers.changed(mobile, mobile.take(1)))
    }

    @Test
    fun theSameServersOrNoneAtAllDoNot() {
        val wifi = listOf("/192.168.1.1", "/192.168.1.2")
        assertFalse(DnsServers.changed(wifi, wifi))
        assertFalse(DnsServers.changed(wifi, wifi.reversed()))
        assertFalse(DnsServers.changed(wifi, listOf("192.168.1.2", "192.168.1.1", "192.168.1.1")))
        // The network went away: nothing to resolve, nothing to restart for.
        assertFalse(DnsServers.changed(wifi, emptyList()))
        assertFalse(DnsServers.changed(emptyList(), emptyList()))
        // A phone on the public resolvers that now names them itself.
        assertFalse(DnsServers.changed(emptyList(), listOf("8.8.8.8", "1.1.1.1")))
    }
}
