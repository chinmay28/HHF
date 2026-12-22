package com.hhf.portfolio.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

class ServerSupervisorTest {
    @get:Rule
    val tmp = TemporaryFolder()

    private val secret = "0123456789abcdef".repeat(4)

    /** What a healthy hhf prints first. */
    private val announce = "echo 'hhf 9.9.9 listening on http://127.0.0.1:8127'"

    /** Keeps running until it is told to stop, as a server does. */
    private val serve = "while true; do sleep 0.05; done"

    /** A stand-in for hhf: a shell script that ignores its arguments. */
    private fun script(body: String): File = File(tmp.root, "fake-hhf-${System.nanoTime()}.sh").apply {
        writeText("#!/bin/sh\n$body\n")
        setExecutable(true)
    }

    private fun launch(binary: File, port: Int = 8127) = ServerLaunch(
        binary = binary,
        dataFile = File(tmp.root, "files/hhf.json"),
        homeDir = File(tmp.root, "files"),
        cacheDir = File(tmp.root, "cache"),
        port = port,
        password = secret,
        dnsServers = listOf("192.168.1.1"),
    )

    private fun waitFor(timeoutMs: Long = 10_000, cond: () -> Boolean) {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (!cond()) {
            if (System.currentTimeMillis() > deadline) throw AssertionError("timed out")
            Thread.sleep(20)
        }
    }

    @Test
    fun restartPolicyBacksOffThenGivesUp() {
        val p = RestartPolicy(maxCrashes = 3, windowMs = 1_000, firstDelayMs = 100, maxDelayMs = 250)
        assertEquals(100L, p.nextDelay(listOf(0), 0))
        assertEquals(200L, p.nextDelay(listOf(0, 10), 10))
        assertNull(p.nextDelay(listOf(0, 10, 20), 20))
        // Old exits fall out of the window.
        assertEquals(100L, p.nextDelay(listOf(0, 10, 2_000), 2_000))
        assertEquals(250L, RestartPolicy(maxCrashes = 10, firstDelayMs = 100, maxDelayMs = 250).nextDelay(List(5) { 0L }, 0))
    }

    @Test
    fun runsTheServerWithItsEnvironmentAndStopsIt() {
        // Left behind by the stand-in when it is asked, politely, to stop.
        val asked = File(tmp.root, "asked-to-stop")
        val bin = script(
            "$announce\n" +
                "echo \"home=\$HOME tmp=\$TMPDIR dns=\$HHF_DNS pw=\${#HHF_PASSWORD} cwd=\$(pwd) args=\$*\"\n" +
                "trap 'touch \"$asked\"; exit 0' TERM\n$serve",
        )
        val log = File(tmp.root, "logs/server.log")
        val states = CopyOnWriteArrayList<ServerState>()
        val probed = CopyOnWriteArrayList<Origin>()
        val sup = ServerSupervisor({ launch(bin) }, log, { states += it }, healthy = { o, _ -> probed += o; "9.9.9" })

        sup.start()
        waitFor { sup.state is ServerState.Running }
        assertEquals(ServerState.Running(Origin.loopback(8127), "9.9.9"), sup.state)
        assertEquals(listOf(Origin.loopback(8127)), probed.toList())
        assertTrue(sup.running)
        waitFor { log.readText().contains("home=") }
        val out = log.readText()
        val files = File(tmp.root, "files").absolutePath
        assertTrue(out, out.contains("home=$files tmp=${File(tmp.root, "cache").absolutePath} dns=192.168.1.1 pw=64 cwd=$files "))
        assertTrue(out, out.contains("args=serve --host 127.0.0.1 --port 8127 --data $files/hhf.json"))
        // The password reaches the server and never the log.
        assertFalse(out.contains(secret))

        sup.stop()
        assertEquals(ServerState.Stopped, sup.state)
        assertFalse(sup.running)
        // SIGTERM, which the server answers by finishing up, not SIGKILL.
        assertTrue(asked.exists())
        assertEquals(ServerState.Starting, states.first())
        assertEquals(ServerState.Stopped, states.last())
    }

    @Test
    fun theOriginIsWhateverTheServerSaysItGot() {
        // Started with --port 0: only the server knows which port that became.
        val bin = script("echo 'hhf dev listening on http://127.0.0.1:43117'\necho 'data file: /x/hhf.json'\n$serve")
        val sup = ServerSupervisor({ launch(bin, port = PortPolicy.ANY) }, File(tmp.root, "server.log"), {}, healthy = { _, _ -> "dev" })
        sup.start()
        waitFor { sup.state is ServerState.Running }
        assertEquals(ServerState.Running(Origin.loopback(43117), "dev"), sup.state)
        sup.stop()
    }

    @Test
    fun eachStartAsksForTheLaunchAfresh() {
        val bin = script("$announce\n$serve")
        val launches = AtomicInteger()
        val sup = ServerSupervisor({ launches.incrementAndGet(); launch(bin) }, File(tmp.root, "server.log"), {}, healthy = { _, _ -> "v" })
        sup.start()
        waitFor { sup.state is ServerState.Running }
        sup.start() // already wanted: nothing happens
        sup.stop()
        sup.start()
        waitFor { sup.state is ServerState.Running }
        sup.stop()
        assertEquals(2, launches.get())
    }

    @Test
    fun aServerThatKeepsDyingIsLeftDown() {
        val bin = script("echo 'hhf: listen tcp 127.0.0.1:8127: bind: address already in use'; exit 1")
        val log = File(tmp.root, "server.log")
        val states = CopyOnWriteArrayList<ServerState>()
        val sup = ServerSupervisor(
            { launch(bin) }, log, { states += it }, healthy = { _, _ -> "never asked" },
            policy = RestartPolicy(maxCrashes = 3, windowMs = 60_000, firstDelayMs = 10, maxDelayMs = 20),
        )
        sup.start()
        waitFor { sup.state is ServerState.Failed }
        val failed = sup.state as ServerState.Failed
        assertEquals(1, failed.exitCode)
        assertTrue(failed.logTail, failed.logTail.contains("address already in use"))
        assertTrue(failed.logTail, failed.logTail.contains("[app] server exited with status 1"))
        assertEquals(2, states.count { it is ServerState.Restarting })
        assertEquals(0, states.count { it is ServerState.Running })
        assertFalse(sup.running)
    }

    @Test
    fun aServerThatNeverSaysWhereItListensIsRestarted() {
        val runs = File(tmp.root, "runs")
        // Silent the first time, a proper server the second.
        val bin = script("if [ -e '$runs' ]; then $announce; else touch '$runs'; echo 'warming up'; fi\n$serve")
        val log = File(tmp.root, "server.log")
        val sup = ServerSupervisor(
            { launch(bin) }, log, {}, healthy = { _, _ -> "v2" },
            policy = RestartPolicy(firstDelayMs = 10), announceMs = 300,
        )
        sup.start()
        waitFor { sup.state is ServerState.Running }
        assertTrue(log.readText().contains("did not say where it is listening"))
        sup.stop()
    }

    @Test
    fun aServerThatNeverAnswersIsRestarted() {
        val bin = script("$announce\n$serve")
        val log = File(tmp.root, "server.log")
        val answered = AtomicInteger()
        val sup = ServerSupervisor(
            { launch(bin) }, log, {},
            healthy = { _, _ -> if (answered.incrementAndGet() >= 2) "v2" else null },
            policy = RestartPolicy(firstDelayMs = 10),
        )
        sup.start()
        waitFor { sup.state is ServerState.Running }
        assertTrue(log.readText().contains("did not answer in time"))
        sup.stop()
    }

    @Test
    fun aMissingBinaryFailsAtOnce() {
        val sup = ServerSupervisor({ launch(File(tmp.root, "absent")) }, File(tmp.root, "server.log"), {}, healthy = { _, _ -> "x" })
        sup.start()
        waitFor { sup.state is ServerState.Failed }
        assertTrue((sup.state as ServerState.Failed).logTail.contains("could not start"))
        assertFalse(sup.running)
    }

    @Test
    fun theLogIsRolledOverWhenLarge() {
        val bin = script("$announce\n$serve")
        val log = File(tmp.root, "server.log").apply { writeText("x".repeat(200)) }
        val sup = ServerSupervisor({ launch(bin) }, log, {}, healthy = { _, _ -> "v" }, maxLogBytes = 100)
        sup.start()
        waitFor { sup.state is ServerState.Running }
        sup.stop()
        assertEquals("x".repeat(200), File(log.path + ".1").readText())
        assertFalse(log.readText().contains("xxx"))
        assertTrue(log.readText().contains("listening on"))
    }

    @Test
    fun theTailIsTheEndOfTheLog() {
        val log = File(tmp.root, "server.log").apply { writeText("a".repeat(50) + "the end") }
        val sup = ServerSupervisor({ launch(File("x")) }, log, {}, healthy = { _, _ -> null })
        assertEquals("the end", sup.tail(maxChars = 7))
        assertEquals(57, sup.tail().length)
        assertEquals("", ServerSupervisor({ launch(File("x")) }, File(tmp.root, "none.log"), {}, healthy = { _, _ -> null }).tail())
    }

    @Test
    fun staleServersAreFoundByTheirProgram() {
        val proc = tmp.newFolder("proc")
        val bin = File("/data/app/lib/arm64/libhhf.so")
        fun proc(pid: String, argv: String?) {
            val d = File(proc, pid).apply { mkdirs() }
            if (argv != null) File(d, "cmdline").writeBytes(argv.replace(' ', '\u0000').toByteArray())
        }
        proc("101", "/data/app/lib/arm64/libhhf.so serve --host 127.0.0.1 --port 8127")
        proc("102", "/system/bin/app_process com.hhf.portfolio")
        proc("103", null)
        proc("self", "/data/app/lib/arm64/libhhf.so")
        proc("104", "/data/app/lib/arm64/libhhf.so serve")
        proc("105", "/data/app/lib/arm64/libhhf.so.old serve")
        assertEquals(listOf(101), StaleServers.find(proc, bin, self = 104))
        assertEquals(listOf(101, 104), StaleServers.find(proc, bin))
        assertEquals(emptyList<Int>(), StaleServers.find(File(tmp.root, "nope"), bin))
    }

    @Test(timeout = 20_000)
    fun stopKillsAServerThatIgnoresSigterm() {
        val bin = script("$announce\ntrap '' TERM\n$serve")
        val sup = ServerSupervisor({ launch(bin) }, File(tmp.root, "server.log"), {}, healthy = { _, _ -> "v" }, stopGraceMs = 300)
        sup.start()
        waitFor { sup.state is ServerState.Running }
        val t0 = System.nanoTime()
        sup.stop()
        assertTrue(TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - t0) < 10_000)
        assertEquals(ServerState.Stopped, sup.state)
    }
}
