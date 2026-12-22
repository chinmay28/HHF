package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class FileNamesTest {
    @Test
    fun ordinaryNamesAreKept() {
        assertEquals("hhf-backup-2027-01-04.json", FileNames.sanitize("hhf-backup-2027-01-04.json"))
        assertEquals("HHF2026-QQQM70-VTI30-Investor-Guide.pdf", FileNames.sanitize("HHF2026-QQQM70-VTI30-Investor-Guide.pdf"))
        assertEquals("Überblick 2027.csv", FileNames.sanitize("  Überblick 2027.csv "))
    }

    @Test
    fun foldersAndTraversalAreStripped() {
        assertEquals("passwd", FileNames.sanitize("../../etc/passwd"))
        assertEquals("evil.csv", FileNames.sanitize("..\\..\\evil.csv"))
        assertEquals("b.json", FileNames.sanitize("/a/b.json"))
        assertEquals("download", FileNames.sanitize("a/"))
        assertEquals("download", FileNames.sanitize(".."))
    }

    @Test
    fun hiddenControlAndReservedCharactersGo() {
        assertEquals("bashrc", FileNames.sanitize(".bashrc"))
        assertEquals("ab.csv", FileNames.sanitize("a\u0000b\n.csv"))
        assertEquals("what.csv", FileNames.sanitize("wh<a>t?*|\":.csv"))
    }

    @Test
    fun neverEmpty() {
        assertEquals("download", FileNames.sanitize(null))
        assertEquals("download", FileNames.sanitize(""))
        assertEquals("download", FileNames.sanitize(" . "))
        assertEquals("hhf-file", FileNames.sanitize("///", fallback = "hhf-file"))
    }

    @Test
    fun longNamesAreCutButKeepTheirExtension() {
        val cut = FileNames.sanitize("x".repeat(400) + ".json")
        assertTrue(cut.endsWith(".json"))
        assertEquals(180, cut.toByteArray().size)
        // Counted in bytes, and never cut through a character.
        val wide = FileNames.sanitize("ü".repeat(200) + ".csv")
        assertTrue(wide.endsWith(".csv"))
        assertTrue(wide.toByteArray().size <= 180)
        assertEquals("ü".repeat(88) + ".csv", wide)
    }

    @Test
    fun readsTheNameAServerGives() {
        assertEquals("hhf-transactions.csv", FileNames.fromContentDisposition("""attachment; filename="hhf-transactions.csv""""))
        assertEquals("guide.pdf", FileNames.fromContentDisposition("inline; filename=guide.pdf"))
        assertEquals("a b.csv", FileNames.fromContentDisposition("""attachment; filename="a b.csv"; size=3"""))
        assertEquals("q\"uote.csv", FileNames.fromContentDisposition("""attachment; filename="q\"uote.csv""""))
        assertEquals("Überblick.csv", FileNames.fromContentDisposition("attachment; filename=\"fallback.csv\"; filename*=UTF-8''%C3%9Cberblick.csv"))
        assertNull(FileNames.fromContentDisposition("attachment"))
        assertNull(FileNames.fromContentDisposition(null))
        assertNull(FileNames.fromContentDisposition(""))
    }

    @Test
    fun aDownloadIsNamedByTheServerElseByItsAddress() {
        val origin = "http://127.0.0.1:8127"
        assertEquals(
            "hhf-backup-2027-01-04.json",
            FileNames.forDownload("""attachment; filename="hhf-backup-2027-01-04.json"""", "$origin/api/backup"),
        )
        assertEquals("guide.pdf", FileNames.forDownload(null, "$origin/guide.pdf"))
        assertEquals("export", FileNames.forDownload(null, "$origin/api/prices/export?symbol=VTI"))
        assertEquals("a b.csv", FileNames.forDownload("", "$origin/files/a%20b.csv"))
        assertEquals("download", FileNames.forDownload(null, "$origin/"))
        // A name from the server is cleaned like any other.
        assertEquals("evil.sh", FileNames.forDownload("""attachment; filename="../../evil.sh"""", "$origin/x"))
    }
}
