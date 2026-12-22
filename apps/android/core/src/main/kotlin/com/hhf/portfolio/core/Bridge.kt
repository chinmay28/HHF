package com.hhf.portfolio.core

import org.json.JSONObject
import java.util.Base64

/**
 * What the tracker's page asks the app to do, through `HHFAndroid`.
 *
 * A web view has no Downloads folder and cannot show a PDF, and nothing
 * outside the page can read a file the page made. So a small script the app
 * adds to the page (assets/hhf-bridge.js) defines `HHFAndroid`, whose
 * methods send one of these as a JSON message:
 *
 *     {"t":"save","name":"hhf-backup.json","mime":"application/json","data":"<base64>"}
 *     {"t":"open","name":"guide.pdf","mime":"application/pdf","data":"<base64>"}
 *     {"t":"settings"}
 *
 * Messages arrive only from the tracker's own origin; the web view enforces
 * that, not this code. What is checked here is that a message is one of the
 * three, and that a file is a name, a type and real base64 of a sane size.
 */
sealed class BridgeRequest {
    /** `HHFAndroid.saveFile`: put the file in Downloads. */
    data class SaveFile(val file: BridgeFile) : BridgeRequest()

    /** `HHFAndroid.openFile`: show the file in whichever app opens its type. */
    data class OpenFile(val file: BridgeFile) : BridgeRequest()

    /** `HHFAndroid.openSettings`: the app's own settings screen. */
    data object OpenSettings : BridgeRequest()

    companion object {
        /**
         * The most base64 a message may carry: a little over the largest
         * body the server itself accepts (32 MiB), written as base64.
         */
        const val MAX_BASE64_CHARS = 48 * 1024 * 1024

        fun parse(message: String, maxBase64Chars: Int = MAX_BASE64_CHARS): Result<BridgeRequest> = runCatching {
            val m = JSONObject(message)
            when (val t = m.optString("t")) {
                "save" -> SaveFile(file(m, maxBase64Chars))
                "open" -> OpenFile(file(m, maxBase64Chars))
                "settings" -> OpenSettings
                else -> throw IllegalArgumentException("unknown message ${if (t.isEmpty()) "(no type)" else "\"$t\""}")
            }
        }

        private fun file(m: JSONObject, maxBase64Chars: Int): BridgeFile {
            val data = m.optString("data")
            require(data.length <= maxBase64Chars) { "the file is too large to hand over" }
            val bytes = try {
                // Line breaks are allowed in base64 and some encoders add them.
                Base64.getDecoder().decode(data.filterNot { it == '\n' || it == '\r' || it == ' ' })
            } catch (_: IllegalArgumentException) {
                throw IllegalArgumentException("the file's contents are not base64")
            }
            return BridgeFile(
                name = FileNames.sanitize(m.optString("name"), fallback = "hhf-file"),
                mime = mimeType(m.optString("mime")),
                bytes = bytes,
            )
        }

        /** A type of the form kind/subtype, without parameters; anything else is "any file". */
        private fun mimeType(given: String): String {
            val bare = given.substringBefore(';').trim().lowercase()
            return if (Regex("[a-z0-9.+-]+/[a-z0-9.+-]+").matches(bare)) bare else "application/octet-stream"
        }
    }
}

/** A file the page handed over: a safe name, a plain MIME type, and its bytes. */
class BridgeFile(val name: String, val mime: String, val bytes: ByteArray)
