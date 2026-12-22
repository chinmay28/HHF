package com.hhf.portfolio.core

import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.net.HttpURLConnection
import java.net.URI

/**
 * The app's side of its agreement with `hhf serve`, checked against the real
 * server: built for this machine by the `buildHostServer` task and started
 * exactly as the app starts it on a phone — the same [ServerLaunch], run by
 * the same [ServerSupervisor], found through the same first line of output,
 * health check and session cookie.
 *
 * Skipped when the build has no Go to make the server with (-PhhfServer=false).
 */
class ServerContractTest {
    @get:Rule
    val tmp = TemporaryFolder()

    private lateinit var binary: File
    private lateinit var dataFile: File
    private lateinit var log: File
    private val password = SessionSecret.generate()
    private var supervisor: ServerSupervisor? = null

    @Before
    fun findTheServer() {
        val path = System.getProperty("hhf.test.binary").orEmpty()
        assumeTrue("no hhf binary was built for this run", path.isNotEmpty() && File(path).canExecute())
        binary = File(path)
        dataFile = File(tmp.root, "files/hhf.json")
        log = File(tmp.root, "files/logs/server.log")
    }

    @After
    fun stopTheServer() {
        supervisor?.stop()
    }

    private fun start(port: Int, dns: List<String> = listOf("/192.168.1.1")): ServerState.Running {
        val sup = ServerSupervisor(
            launch = {
                ServerLaunch(
                    binary = binary,
                    dataFile = dataFile,
                    homeDir = File(tmp.root, "files"),
                    cacheDir = File(tmp.root, "cache"),
                    port = port,
                    password = password,
                    dnsServers = dns,
                )
            },
            logFile = log,
            onState = {},
            healthy = { origin, alive -> Health.await(timeoutMs = 15_000, stillWanted = alive) { Health.probe(origin) } },
        )
        supervisor = sup
        sup.start()
        val deadline = System.currentTimeMillis() + 30_000
        while (sup.state !is ServerState.Running) {
            val s = sup.state
            if (s is ServerState.Failed) throw AssertionError("the server would not start:\n${s.logTail}")
            if (System.currentTimeMillis() > deadline) throw AssertionError("the server did not start:\n${sup.tail()}")
            Thread.sleep(20)
        }
        return sup.state as ServerState.Running
    }

    private class Answer(val status: Int, val body: String, val headers: Map<String, List<String>>)

    private fun get(url: String, vararg headers: Pair<String, String>): Answer {
        val conn = URI(url).toURL().openConnection() as HttpURLConnection
        conn.instanceFollowRedirects = false
        conn.connectTimeout = 5_000
        conn.readTimeout = 10_000
        for ((k, v) in headers) conn.setRequestProperty(k, v)
        try {
            val status = conn.responseCode
            val body = (if (status < 400) conn.inputStream else conn.errorStream)?.use { String(it.readBytes()) }.orEmpty()
            return Answer(status, body, conn.headerFields.orEmpty())
        } finally {
            conn.disconnect()
        }
    }

    @Test
    fun theServerStartsAsTheAppStartsItAndSaysWhereItIs() {
        val port = PortPolicy.choose()
        val running = start(port)

        // The first line is the one ListeningLine reads, the second names the data file.
        val lines = log.readLines()
        val listening = ListeningLine.parse(lines[0])
        assertEquals(Listening(running.version, running.origin), listening)
        assertEquals("data file: ${dataFile.absolutePath}", lines[1])
        assertTrue(running.origin.loopback)
        assertEquals("127.0.0.1", running.origin.host)
        if (port != PortPolicy.ANY) assertEquals(port, running.origin.port)
        // The version the build stamped in is the one health reports.
        System.getProperty("hhf.test.version")?.let { assertEquals(it, running.version) }
        assertTrue("the data file was not created", dataFile.isFile)
        assertFalse("the password is in the log", log.readText().contains(password))
    }

    @Test
    fun aPortTheSystemChoosesIsLearnedFromTheFirstLine() {
        val running = start(PortPolicy.ANY)
        assertTrue(running.origin.port in 1024..65535)
        assertEquals(running.version, Health.probe(running.origin))
    }

    @Test
    fun healthNeedsNoSessionAndNamesTheApp() {
        val running = start(PortPolicy.ANY)
        val health = get(running.origin.url("/api/health"))
        assertEquals(200, health.status)
        assertEquals(running.version, Health.version(health.body))
        assertTrue(health.body, health.body.contains("\"app\":\"hhf\""))
    }

    @Test
    fun theCookieTheAppDerivesOpensTheApiAndNothingElseDoes() {
        val origin = start(PortPolicy.ANY).origin
        val overview = origin.url("/api/overview")

        assertEquals(401, get(overview).status)
        assertEquals(401, get(overview, "Cookie" to "${Session.COOKIE}=${Session.token("wrong password")}").status)
        assertEquals(401, get(overview, "Cookie" to "${Session.COOKIE}=$password").status)

        val signedIn = get(overview, "Cookie" to Session.cookieHeader(password))
        assertEquals(signedIn.body, 200, signedIn.status)
        assertTrue(signedIn.body, signedIn.body.trimStart().startsWith("{"))

        // The cookie the app hands the web view is the same name and value.
        assertTrue(Session.cookie(password).startsWith(Session.cookieHeader(password) + ";"))
        // And the server agrees the page is signed in, so it shows no sign-in screen.
        val session = get(origin.url("/api/session"), "Cookie" to Session.cookieHeader(password))
        assertTrue(session.body, session.body.contains("\"signedIn\":true"))
        assertTrue(session.body, session.body.contains("\"passwordRequired\":true"))
        // Prices are fetched: the app never passes --no-fetch.
        assertTrue(session.body, session.body.contains("\"canFetch\":true"))
    }

    @Test
    fun theWebClientAndTheGuideAreServedFromTheSameOrigin() {
        val origin = start(PortPolicy.ANY).origin
        val page = get(origin.url("/"))
        assertEquals(200, page.status)
        assertTrue(page.body.lowercase().contains("<!doctype html>"))

        // The guide is behind the session, and is what the download fallback saves.
        assertEquals(401, get(origin.url("/guide.pdf")).status)
        val guide = get(origin.url("/guide.pdf"), "Cookie" to Session.cookieHeader(password))
        assertEquals(200, guide.status)
        assertTrue(guide.body.startsWith("%PDF"))
        assertEquals(
            "HHF2026-QQQM70-VTI30-Investor-Guide.pdf",
            FileNames.forDownload(guide.headers["Content-Disposition"]?.firstOrNull(), origin.url("/guide.pdf")),
        )
    }

    @Test
    fun exportsComeAsAttachmentsTheDownloadFallbackCanName() {
        val origin = start(PortPolicy.ANY).origin
        val cookie = "Cookie" to Session.cookieHeader(password)
        for ((path, name) in listOf(
            "/api/txns/export" to Regex("""hhf-transactions\.csv"""),
            "/api/backup" to Regex("""hhf-backup-\d{4}-\d{2}-\d{2}\.json"""),
        )) {
            val answer = get(origin.url(path), cookie)
            assertEquals(path, 200, answer.status)
            val disposition = answer.headers["Content-Disposition"]?.firstOrNull()
            assertTrue("$path: $disposition", disposition.orEmpty().startsWith("attachment"))
            val named = FileNames.forDownload(disposition, origin.url(path))
            assertTrue("$path was named $named", name.matches(named))
        }
    }

    @Test
    fun onlyTheLoopbackOriginIsAnswered() {
        val origin = start(PortPolicy.ANY).origin
        // A page that reached the server through a name pointed at 127.0.0.1
        // is refused, which is why the web view loads exactly this origin.
        val conn = URI(origin.url("/api/health")).toURL().openConnection() as HttpURLConnection
        assertEquals(200, conn.responseCode)
        conn.disconnect()
        val named = java.net.Socket("127.0.0.1", origin.port).use { s ->
            s.getOutputStream().apply {
                write("GET /api/health HTTP/1.1\r\nHost: tracker.example:${origin.port}\r\nConnection: close\r\n\r\n".toByteArray())
                flush()
            }
            s.getInputStream().bufferedReader().readLine().orEmpty()
        }
        assertTrue(named, named.contains(" 403 "))
    }

    @Test
    fun stoppingEndsTheServerAndFreesItsPort() {
        val origin = start(PortPolicy.ANY).origin
        assertFalse(PortPolicy.isFree(origin.port))
        supervisor!!.stop()
        assertEquals(ServerState.Stopped, supervisor!!.state)
        assertTrue(PortPolicy.isFree(origin.port))
        assertEquals(null, Health.probe(origin, connectTimeoutMs = 300, readTimeoutMs = 300))
        // It went when asked, without having to be killed: no exit was logged
        // as a crash, and the record is still there to open next time.
        assertFalse(log.readText().contains("[app] server exited"))
        assertTrue(dataFile.isFile)
    }

    @Test
    fun aRestartComesBackOnTheSamePortWithTheSameRecord() {
        val port = PortPolicy.choose()
        assumeTrue("no stable port is free on this machine", port != PortPolicy.ANY)
        val first = start(port).origin
        val before = dataFile.readText()
        supervisor!!.stop()
        // A new network's DNS servers are the usual reason for a restart.
        val second = start(PortPolicy.choose(), dns = listOf("/10.20.30.40")).origin
        assertEquals(first, second)
        assertEquals(before, dataFile.readText())
        assertEquals(200, get(second.url("/api/overview"), "Cookie" to Session.cookieHeader(password)).status)
    }
}
