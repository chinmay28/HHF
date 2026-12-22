package com.hhf.portfolio.core

import java.io.File
import java.security.SecureRandom
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * The session a signed-in browser holds, as the server defines it
 * (internal/server): a cookie whose value is derived from the password, so
 * that anyone who knows the password can make it.
 *
 * The app chooses the password of the server on the phone, so it makes the
 * cookie too, and the person never sees a sign-in screen for a server that
 * only their own phone can reach.
 */
object Session {
    /** The cookie's name. */
    const val COOKIE = "hhf_session"

    private const val MESSAGE = "hhf-session-v1"

    /** The cookie's value for [password]: HMAC-SHA256 keyed by the password, in lowercase hex. */
    fun token(password: String): String {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(password.toByteArray(Charsets.UTF_8), "HmacSHA256"))
        return hex(mac.doFinal(MESSAGE.toByteArray(Charsets.US_ASCII)))
    }

    /**
     * The whole cookie as a Set-Cookie line, with the attributes the server's
     * own sign-in gives it: for every path, hidden from scripts, and never
     * sent along with a request another site started.
     */
    fun cookie(password: String): String = "$COOKIE=${token(password)}; Path=/; HttpOnly; SameSite=Strict"

    /** What a client that is not a browser sends: the `Cookie` request header. */
    fun cookieHeader(password: String): String = "$COOKIE=${token(password)}"

    internal fun hex(bytes: ByteArray): String = buildString(bytes.size * 2) {
        for (b in bytes) {
            append(HEX[(b.toInt() shr 4) and 0xf])
            append(HEX[b.toInt() and 0xf])
        }
    }

    private const val HEX = "0123456789abcdef"
}

/**
 * The password of the server on the phone: 32 random bytes in hex, made once
 * and kept in a file only the app can read. Nobody types it; it exists so
 * that another app on the phone, which can reach 127.0.0.1 as well as this
 * one, cannot read the record.
 */
object SessionSecret {
    private const val BYTES = 32

    fun generate(random: SecureRandom = SecureRandom()): String =
        Session.hex(ByteArray(BYTES).also { random.nextBytes(it) })

    /** Whether [s] is a secret this code made: exactly 64 lowercase hex digits. */
    fun isValid(s: String): Boolean = s.length == BYTES * 2 && s.all { it in '0'..'9' || it in 'a'..'f' }

    /**
     * The secret in [file], or a new one written there when the file is
     * missing or does not hold one. Written beside the file and renamed into
     * place, so a crash never leaves half a secret behind.
     */
    @Synchronized
    fun loadOrCreate(file: File, random: SecureRandom = SecureRandom()): String {
        runCatching { file.readText().trim() }.getOrNull()?.takeIf(::isValid)?.let { return it }
        val secret = generate(random)
        file.parentFile?.mkdirs()
        val tmp = File(file.path + ".tmp")
        tmp.writeText(secret + "\n")
        tmp.setReadable(false, false)
        tmp.setReadable(true, true)
        tmp.setWritable(false, false)
        tmp.setWritable(true, true)
        if (!tmp.renameTo(file)) {
            file.writeText(secret + "\n")
            tmp.delete()
        }
        return secret
    }
}
