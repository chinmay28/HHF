package com.hhf.portfolio.core

import java.util.Locale

/**
 * Turns an <input accept="…"> into the MIME types Android's file picker
 * is asked for.
 *
 * Two things stand between a page's accept list and a picker that offers the
 * right files:
 *
 *  - A page writes extensions as well as types — an import accepts
 *    ".csv,text/csv" — and a picker handed ".csv" as a type offers nothing
 *    at all. Extensions are looked up; one with no known type cannot be said
 *    to the picker, so the answer is then "anything".
 *  - Android has no single type for a CSV or JSON file. The same file is
 *    text/csv from one app, text/comma-separated-values from the system's
 *    own storage, text/plain or application/octet-stream from a cloud
 *    drive, and a picker asked for one spelling greys out the rest. So those
 *    two kinds are asked for under every spelling in use.
 *
 * Either way the page checks what it is given, as it does in a browser.
 */
object AcceptTypes {
    private val csv = listOf("text/csv", "text/comma-separated-values", "application/csv", "application/vnd.ms-excel")
    private val json = listOf("application/json", "text/json")

    /** What a storage provider says when it does not know a text file's type. */
    private val untyped = listOf("text/plain", "application/octet-stream")

    /** The types to ask for; empty means any file. [lookup] maps "csv" to a type, or null. */
    fun mimeTypes(accept: List<String>, lookup: (String) -> String?): List<String> {
        val out = LinkedHashSet<String>()
        for (entry in accept.flatMap { it.split(',') }) {
            val a = entry.trim().lowercase(Locale.ROOT)
            when {
                a.isEmpty() -> continue
                a == "*/*" || a == "*" -> return emptyList()
                a == ".csv" -> out += csv
                a == ".json" -> out += json
                a.startsWith(".") -> out += lookup(a.drop(1))?.lowercase(Locale.ROOT) ?: return emptyList()
                Regex("[a-z0-9.+-]+/([a-z0-9.+-]+|\\*)").matches(a) -> out += a
                else -> return emptyList()
            }
        }
        val widened = LinkedHashSet(out)
        if (out.any { it in csv }) widened += csv
        if (out.any { it in json }) widened += json
        if (widened.any { it in csv || it in json }) widened += untyped
        return widened.toList()
    }
}
