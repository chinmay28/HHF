package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ListeningLineTest {
    @Test
    fun readsTheVersionAndWhereTheServerListens() {
        assertEquals(
            Listening("0.1.0", Origin.loopback(8127)),
            ListeningLine.parse("hhf 0.1.0 listening on http://127.0.0.1:8127"),
        )
        // --port 0: whatever the system chose.
        assertEquals(
            Listening("dev", Origin.loopback(43117)),
            ListeningLine.parse("hhf dev listening on http://127.0.0.1:43117\n"),
        )
        assertEquals(
            Listening("1.2.3-rc1+4", Origin("http", "::1", 9000)),
            ListeningLine.parse("hhf 1.2.3-rc1+4 listening on http://[::1]:9000"),
        )
    }

    @Test
    fun otherLinesAreNotIt() {
        assertNull(ListeningLine.parse("data file: /data/user/0/com.hhf.portfolio/files/hhf.json"))
        assertNull(ListeningLine.parse("hhf: listen tcp 127.0.0.1:8127: bind: address already in use"))
        assertNull(ListeningLine.parse("hhf 0.1.0"))
        assertNull(ListeningLine.parse("hhf 0.1.0 listening on 127.0.0.1:8127"))
        assertNull(ListeningLine.parse("xhhf 0.1.0 listening on http://127.0.0.1:8127"))
        assertNull(ListeningLine.parse("hhf 0.1.0 listening on http://127.0.0.1:8127 and more"))
        assertNull(ListeningLine.parse("hhf 0.1.0 listening on http://127.0.0.1:notaport"))
        assertNull(ListeningLine.parse(""))
    }

    @Test
    fun aServerThatIsNotOnThisPhoneIsNotBelieved() {
        assertNull(ListeningLine.parse("hhf 0.1.0 listening on http://0.0.0.0:8127"))
        assertNull(ListeningLine.parse("hhf 0.1.0 listening on http://192.168.1.20:8127"))
        assertNull(ListeningLine.parse("hhf 0.1.0 listening on http://evil.example:8127"))
        assertNull(ListeningLine.parse("hhf 0.1.0 listening on https://127.0.0.1:8127"))
    }
}
