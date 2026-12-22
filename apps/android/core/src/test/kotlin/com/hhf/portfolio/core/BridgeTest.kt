package com.hhf.portfolio.core

import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Base64

class BridgeTest {
    private fun b64(bytes: ByteArray) = Base64.getEncoder().encodeToString(bytes)

    private fun message(t: String, name: String = "hhf-backup.json", mime: String = "application/json", data: String = b64("{}".toByteArray())) =
        JSONObject().put("t", t).put("name", name).put("mime", mime).put("data", data).toString()

    private fun refused(message: String): String {
        val r = BridgeRequest.parse(message)
        assertTrue("accepted: $message", r.isFailure)
        return r.exceptionOrNull()!!.message.orEmpty()
    }

    @Test
    fun saveCarriesTheFile() {
        val bytes = "date,symbol,qty\n2027-01-04,VTI,3\n".toByteArray()
        val r = BridgeRequest.parse(message("save", "hhf-transactions.csv", "text/csv", b64(bytes))).getOrThrow()
        val file = (r as BridgeRequest.SaveFile).file
        assertEquals("hhf-transactions.csv", file.name)
        assertEquals("text/csv", file.mime)
        assertArrayEquals(bytes, file.bytes)
    }

    @Test
    fun openCarriesTheFile() {
        val pdf = ByteArray(420_000) { (it % 251).toByte() }
        val r = BridgeRequest.parse(message("open", "HHF2026-QQQM70-VTI30-Investor-Guide.pdf", "application/pdf", b64(pdf))).getOrThrow()
        val file = (r as BridgeRequest.OpenFile).file
        assertEquals("HHF2026-QQQM70-VTI30-Investor-Guide.pdf", file.name)
        assertEquals("application/pdf", file.mime)
        assertArrayEquals(pdf, file.bytes)
    }

    @Test
    fun settingsNeedsNothingElse() {
        assertEquals(BridgeRequest.OpenSettings, BridgeRequest.parse("""{"t":"settings"}""").getOrThrow())
    }

    @Test
    fun theNameIsMadeSafe() {
        fun nameOf(given: String) =
            (BridgeRequest.parse(message("save", given)).getOrThrow() as BridgeRequest.SaveFile).file.name
        assertEquals("passwd", nameOf("../../etc/passwd"))
        assertEquals("hhf-file", nameOf(""))
        assertEquals("hhf-file", nameOf("/"))
        assertEquals("a.csv", nameOf("C:\\Users\\me\\a.csv"))
    }

    @Test
    fun theTypeIsReducedToAPlainMimeType() {
        fun mimeOf(given: String) =
            (BridgeRequest.parse(message("save", mime = given)).getOrThrow() as BridgeRequest.SaveFile).file.mime
        assertEquals("text/csv", mimeOf("text/csv; charset=utf-8"))
        assertEquals("application/json", mimeOf(" Application/JSON "))
        assertEquals("application/octet-stream", mimeOf(""))
        assertEquals("application/octet-stream", mimeOf("csv"))
        assertEquals("application/octet-stream", mimeOf("text/csv\r\nX-Evil: 1"))
    }

    @Test
    fun base64MayBeWrappedAndMayBeEmpty() {
        val bytes = ByteArray(200) { it.toByte() }
        val wrapped = Base64.getMimeEncoder().encodeToString(bytes)
        assertTrue(wrapped.contains("\r\n"))
        val file = (BridgeRequest.parse(message("save", data = wrapped)).getOrThrow() as BridgeRequest.SaveFile).file
        assertArrayEquals(bytes, file.bytes)
        val empty = (BridgeRequest.parse(message("save", data = "")).getOrThrow() as BridgeRequest.SaveFile).file
        assertEquals(0, empty.bytes.size)
    }

    @Test
    fun whatIsNotBase64IsRefused() {
        assertTrue(refused(message("save", data = "not base64!")).contains("base64"))
        assertTrue(refused(message("open", data = "data:application/pdf;base64,AAAA")).contains("base64"))
        assertTrue(refused(message("save", data = "A")).contains("base64"))
    }

    @Test
    fun aFileTooLargeIsRefusedBeforeItIsDecoded() {
        val data = "A".repeat(64)
        assertTrue(BridgeRequest.parse(message("save", data = data), maxBase64Chars = 64).isSuccess)
        val r = BridgeRequest.parse(message("save", data = data + "AAAA"), maxBase64Chars = 64)
        assertTrue(r.exceptionOrNull()?.message.orEmpty().contains("too large"))
        // The real limit clears the largest body the server accepts, as base64.
        assertTrue(BridgeRequest.MAX_BASE64_CHARS >= (32 shl 20) / 3 * 4)
    }

    @Test
    fun unknownAndBrokenMessagesAreRefused() {
        assertTrue(refused("""{"t":"delete","name":"x"}""").contains("unknown"))
        assertTrue(refused("""{"name":"x"}""").contains("no type"))
        assertTrue(refused("not json").isNotEmpty())
        assertTrue(refused("").isNotEmpty())
        assertTrue(refused("[]").isNotEmpty())
    }
}
