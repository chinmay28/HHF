package com.hhf.portfolio.core

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HostsTest {
    @Test
    fun loopbackIsThisMachineHoweverItIsSpelled() {
        for (h in listOf("127.0.0.1", "127.8.9.10", "localhost", "LOCALHOST", "app.localhost", "::1", "[::1]", "0:0:0:0:0:0:0:1")) {
            assertTrue(h, Hosts.isLoopback(h))
        }
        for (h in listOf("128.0.0.1", "localhost.example.com", "example.com", "::2", "10.0.0.1", "")) {
            assertFalse(h, Hosts.isLoopback(h))
        }
    }

    @Test
    fun privateAddressRangesArePrivate() {
        for (h in listOf(
            "10.0.0.1", "10.255.255.255", "172.16.0.1", "172.31.255.254", "192.168.1.20",
            "169.254.10.10", "100.64.0.1", "100.127.255.255", "127.0.0.1",
            "fd12:3456:789a::1", "fc00::1", "fe80::1", "[fe80::abcd]", "::1",
        )) {
            assertTrue(h, Hosts.isPrivate(h))
        }
    }

    @Test
    fun publicAddressesAreNot() {
        for (h in listOf(
            "8.8.8.8", "172.15.0.1", "172.32.0.1", "192.169.1.1", "100.63.0.1", "100.128.0.1", "11.0.0.1",
            "2001:4860:4860::8888", "2606:4700::1111", "fec0::1",
            // An IPv4 address dressed as IPv6 is not how anyone writes a
            // home server, and is not given the benefit of the doubt.
            "::ffff:192.168.1.1",
        )) {
            assertFalse(h, Hosts.isPrivate(h))
        }
    }

    @Test
    fun namesThatOnlyResolveAtHomeArePrivate() {
        for (h in listOf("nas", "pi", "pi.local", "PI.LOCAL", "tracker.lan", "box.home.arpa", "hhf.internal", "pi.local.")) {
            assertTrue(h, Hosts.isPrivate(h))
        }
        for (h in listOf("example.com", "hhf.example.com", "local.example.com", "mylan.net", "notlocal.org", "")) {
            assertFalse(h, Hosts.isPrivate(h))
        }
    }

    @Test
    fun numbersThatAreNotDottedAddressesAreNotNamesOnTheHomeNetwork() {
        // A single label is a private name, but a browser reads these as
        // addresses, and not the ones they look like.
        for (h in listOf("2130706433", "127.1", "0x7f.0.0.1", "0x7f000001", "10.1", "192.168.1", "1.2.3.4.5", "256.1.1.1")) {
            assertTrue(h, Hosts.looksNumeric(h))
            assertFalse(h, Hosts.isPrivate(h))
            assertFalse(h, Hosts.isLoopback(h))
        }
        // A real address, and a name that merely has digits in it, are fine.
        for (h in listOf("192.168.1.20", "nas", "nas2", "example.com", "::1", "v4.example.com", "1.example")) {
            assertFalse(h, Hosts.looksNumeric(h))
        }
        assertTrue(Hosts.isPrivate("nas2"))
    }

    @Test
    fun nothingHereAsksDns() {
        // A name with a colon that is not an address must come back at once
        // as "not an address", not be looked up.
        assertFalse(Hosts.isPrivate("not:an:address"))
        assertFalse(Hosts.isLoopback("g::1"))
    }
}
