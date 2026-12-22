package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AcceptTypesTest {
    private val known = mapOf("pdf" to "application/pdf", "txt" to "text/plain", "png" to "image/png")
    private fun types(vararg accept: String) = AcceptTypes.mimeTypes(accept.toList()) { known[it] }

    @Test
    fun noAcceptListMeansAnyFile() {
        assertEquals(emptyList<String>(), types())
        assertEquals(emptyList<String>(), types(""))
        assertEquals(emptyList<String>(), types("*/*"))
        assertEquals(emptyList<String>(), types("image/png,*/*"))
    }

    @Test
    fun typesAndKnownExtensionsAreAskedFor() {
        assertEquals(listOf("application/pdf"), types(".pdf"))
        assertEquals(listOf("image/png", "application/pdf"), types("image/png, .PDF"))
        assertEquals(listOf("image/*"), types("image/*"))
        assertEquals(listOf("image/png"), types("image/png", "image/png"))
    }

    @Test
    fun anExtensionWithNoKnownTypeMeansAnyFile() {
        assertEquals(emptyList<String>(), types(".hhf"))
        assertEquals(emptyList<String>(), types(".pdf,.hhf"))
        assertEquals(emptyList<String>(), types("not a type"))
    }

    @Test
    fun aCsvImportIsOfferedEverySpellingOfCsv() {
        val asked = types(".csv,text/csv")
        for (t in listOf(
            "text/csv", "text/comma-separated-values", "application/csv", "application/vnd.ms-excel",
            // What a cloud drive says of a file it does not recognise.
            "text/plain", "application/octet-stream",
        )) {
            assertTrue("$t missing from $asked", t in asked)
        }
        assertEquals(asked.toSet().size, asked.size)
        // The same whichever way the page spells it.
        assertEquals(asked.toSet(), types(".csv").toSet())
        assertEquals(asked.toSet(), types("text/csv").toSet())
        assertEquals(asked.toSet(), types("text/comma-separated-values").toSet())
    }

    @Test
    fun aJsonRestoreIsOfferedEverySpellingOfJson() {
        val asked = types(".json,application/json")
        for (t in listOf("application/json", "text/json", "text/plain", "application/octet-stream")) {
            assertTrue("$t missing from $asked", t in asked)
        }
        assertTrue("text/csv" !in asked)
        assertTrue(types(".csv,.json").containsAll(asked))
    }

    @Test
    fun otherTypesAreNotWidened() {
        assertEquals(listOf("application/pdf"), types("application/pdf"))
        assertEquals(listOf("text/plain"), types(".txt"))
    }
}
