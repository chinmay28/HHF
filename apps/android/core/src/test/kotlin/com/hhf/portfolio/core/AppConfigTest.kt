package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AppConfigTest {
    @Test
    fun withNothingChosenTheAppRunsOnThePhone() {
        assertEquals(AppMode.ON_PHONE, AppConfig().effectiveMode(canRunHere = true))
    }

    @Test
    fun aBuildWithoutTheServerNeedsAnAddressFirst() {
        assertNull(AppConfig().effectiveMode(canRunHere = false))
        assertNull(AppConfig(mode = AppMode.ON_PHONE).effectiveMode(canRunHere = false))
        // An address remembered from before is somewhere to go.
        assertEquals(
            AppMode.REMOTE,
            AppConfig(mode = AppMode.ON_PHONE, serverAddress = "https://hhf.example.com").effectiveMode(canRunHere = false),
        )
    }

    @Test
    fun aChosenModeIsKept() {
        val remote = AppConfig(mode = AppMode.REMOTE, serverAddress = "http://192.168.1.20:8127")
        assertEquals(AppMode.REMOTE, remote.effectiveMode(canRunHere = true))
        assertEquals(AppMode.REMOTE, remote.effectiveMode(canRunHere = false))
        assertEquals(Origin("http", "192.168.1.20", 8127), remote.remoteOrigin().getOrThrow())
        // The address is kept while on the phone, for switching back.
        assertEquals(AppMode.ON_PHONE, remote.copy(mode = AppMode.ON_PHONE).effectiveMode(canRunHere = true))
    }

    @Test
    fun aRemoteChoiceWithNoUsableAddressOpensNothing() {
        assertNull(AppConfig(mode = AppMode.REMOTE).effectiveMode(canRunHere = true))
        assertNull(AppConfig(mode = AppMode.REMOTE, serverAddress = "http://hhf.example.com").effectiveMode(canRunHere = true))
        assertTrue(AppConfig(mode = AppMode.REMOTE).remoteOrigin().isFailure)
    }
}
