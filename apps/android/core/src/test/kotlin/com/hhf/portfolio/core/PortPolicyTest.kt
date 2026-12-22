package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.net.InetAddress
import java.net.ServerSocket

class PortPolicyTest {
    @Test
    fun hhfsOwnPortFirst() {
        assertEquals(8127, PortPolicy.PREFERRED)
        assertEquals((8127..8136).toList(), PortPolicy.candidates())
        assertEquals(8127, PortPolicy.choose { true })
    }

    @Test
    fun theNextFreePortWhenItIsTaken() {
        assertEquals(8128, PortPolicy.choose { it != 8127 })
        assertEquals(8130, PortPolicy.choose { it >= 8130 })
        // The same answer every time for the same ports in the way: that is
        // what keeps the page's saved state across restarts.
        assertEquals(PortPolicy.choose { it != 8127 }, PortPolicy.choose { it != 8127 })
    }

    @Test
    fun theSystemsChoiceWhenAllAreTaken() {
        val asked = mutableListOf<Int>()
        assertEquals(PortPolicy.ANY, PortPolicy.choose { asked += it; false })
        assertEquals(PortPolicy.candidates(), asked)
        assertEquals(0, PortPolicy.ANY)
    }

    @Test
    fun candidatesStayInRange() {
        assertEquals(listOf(65534, 65535), PortPolicy.candidates(preferred = 65534, tries = 5))
        assertEquals(listOf(9000), PortPolicy.candidates(preferred = 9000, tries = 1))
        assertEquals(emptyList<Int>(), PortPolicy.candidates(tries = 0))
    }

    @Test
    fun aPortSomethingListensOnIsNotFree() {
        ServerSocket(0, 1, InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))).use { held ->
            assertFalse(PortPolicy.isFree(held.localPort))
            assertEquals(PortPolicy.ANY, PortPolicy.choose(preferred = held.localPort, tries = 1))
        }
    }

    @Test
    fun aPortJustClosedIsFreeAgain() {
        val port = ServerSocket(0, 1, InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))).use { it.localPort }
        assertTrue(PortPolicy.isFree(port))
        // Asking does not hold on to it.
        assertTrue(PortPolicy.isFree(port))
        assertFalse(PortPolicy.isFree(70_000))
    }
}
