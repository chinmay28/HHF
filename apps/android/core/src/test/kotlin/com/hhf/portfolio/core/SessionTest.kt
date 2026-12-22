package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.security.SecureRandom

class SessionTest {
    @get:Rule
    val tmp = TemporaryFolder()

    @Test
    fun tokenMatchesTheServersOwn() {
        // The vector agreed with internal/server: SessionToken("correct horse battery staple").
        assertEquals(
            "60f3232135d889287e11f41d986b66b949ddf33413a6e964e27f216641e6b982",
            Session.token("correct horse battery staple"),
        )
    }

    @Test
    fun tokenIsKeyedOnThePasswordsUtf8Bytes() {
        assertEquals(64, Session.token("pässwörd ✓").length)
        assertNotEquals(Session.token("a"), Session.token("b"))
        assertTrue(Session.token("x").all { it in "0123456789abcdef" })
    }

    @Test
    fun cookieCarriesTheAttributesTheServerSets() {
        val token = Session.token("pw")
        assertEquals("hhf_session=$token; Path=/; HttpOnly; SameSite=Strict", Session.cookie("pw"))
        assertEquals("hhf_session=$token", Session.cookieHeader("pw"))
    }

    @Test
    fun aSecretIsThirtyTwoRandomBytesInHex() {
        val a = SessionSecret.generate()
        val b = SessionSecret.generate()
        assertEquals(64, a.length)
        assertTrue(SessionSecret.isValid(a))
        assertNotEquals(a, b)
        // All 32 bytes come from the generator, in order.
        val fixed = object : SecureRandom() {
            override fun nextBytes(bytes: ByteArray) {
                for (i in bytes.indices) bytes[i] = (i * 8 + 1).toByte()
            }
        }
        assertEquals(
            "0109111921293139414951596169717981899199a1a9b1b9c1c9d1d9e1e9f1f9",
            SessionSecret.generate(fixed),
        )
    }

    @Test
    fun onlyItsOwnSecretsAreValid() {
        assertFalse(SessionSecret.isValid(""))
        assertFalse(SessionSecret.isValid("a".repeat(63)))
        assertFalse(SessionSecret.isValid("a".repeat(65)))
        assertFalse(SessionSecret.isValid("A".repeat(64)))
        assertFalse(SessionSecret.isValid("g".repeat(64)))
        assertTrue(SessionSecret.isValid("0123456789abcdef".repeat(4)))
    }

    @Test
    fun theSecretIsMadeOnceAndKept() {
        val file = File(tmp.root, "private/session-secret")
        val first = SessionSecret.loadOrCreate(file)
        assertTrue(SessionSecret.isValid(first))
        assertEquals(first + "\n", file.readText())
        assertEquals(first, SessionSecret.loadOrCreate(file))
        assertFalse(File(file.path + ".tmp").exists())
    }

    @Test
    fun aDamagedSecretIsReplaced() {
        val file = tmp.newFile("session-secret")
        file.writeText("not a secret")
        val made = SessionSecret.loadOrCreate(file)
        assertTrue(SessionSecret.isValid(made))
        assertEquals(made, file.readText().trim())
        file.writeText("")
        assertTrue(SessionSecret.isValid(SessionSecret.loadOrCreate(file)))
    }
}
