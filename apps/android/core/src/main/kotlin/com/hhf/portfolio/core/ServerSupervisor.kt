package com.hhf.portfolio.core

import java.io.File
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit

/** How a server that keeps dying is restarted, and when it is left down. */
class RestartPolicy(
    /** This many exits within [windowMs] and it is left down. */
    private val maxCrashes: Int = 5,
    private val windowMs: Long = 120_000,
    private val firstDelayMs: Long = 500,
    private val maxDelayMs: Long = 15_000,
) {
    /**
     * The wait before the next start, given when the server exited before
     * (oldest first, the latest included), or null to give up.
     */
    fun nextDelay(crashes: List<Long>, now: Long): Long? {
        val recent = crashes.count { now - it < windowMs }
        if (recent >= maxCrashes) return null
        val doublings = (recent - 1).coerceIn(0, 20)
        return (firstDelayMs shl doublings).coerceAtMost(maxDelayMs)
    }
}

/** What the server on the phone is doing. */
sealed class ServerState {
    data object Stopped : ServerState()
    data object Starting : ServerState()

    /** Up and answering at [origin], which is where the web view goes. */
    data class Running(val origin: Origin, val version: String) : ServerState()

    /** It exited by itself; another start follows after [retryInMs]. */
    data class Restarting(val exitCode: Int, val retryInMs: Long) : ServerState()

    /** It kept exiting, and has been left down. [logTail] is what it last said. */
    data class Failed(val exitCode: Int, val logTail: String) : ServerState()
}

/**
 * Runs `hhf serve` as a child process and keeps it running.
 *
 * Each start asks [launch] afresh, so a new start picks up a new port or new
 * DNS servers. The server's output is read line by line into [logFile]
 * (rolled over to `.1` beside it when it passes [maxLogBytes] at a start),
 * and its first line says where it is listening (see [ListeningLine]); the
 * server counts as running once [healthy] gets an answer from there. One
 * that says nothing within [announceMs], or never answers, is ended and
 * counted as an exit.
 *
 * A server that exits by itself is started again under [policy]. [stop] asks
 * it to stop (SIGTERM, which hhf answers by finishing the requests in flight)
 * and kills it only if it has not gone in [stopGraceMs]. Anything it prints
 * after being asked to stop is not kept: asking closes the pipe it prints to.
 *
 * [healthy] is called on the supervisor's own thread: it should block until
 * the server answers and return its version, or null if it never did.
 */
class ServerSupervisor(
    private val launch: () -> ServerLaunch,
    private val logFile: File,
    private val onState: (ServerState) -> Unit,
    private val healthy: (origin: Origin, stillWanted: () -> Boolean) -> String?,
    private val policy: RestartPolicy = RestartPolicy(),
    private val maxLogBytes: Long = 1L shl 20,
    private val announceMs: Long = 20_000,
    private val stopGraceMs: Long = 8_000,
    private val clock: () -> Long = System::currentTimeMillis,
) {
    private val lock = Object()
    private var process: Process? = null
    private var thread: Thread? = null
    private var wanted = false

    @Volatile
    var state: ServerState = ServerState.Stopped
        private set

    val running: Boolean get() = synchronized(lock) { wanted }

    /** Starts the server unless it is already wanted. Returns at once. */
    fun start() {
        synchronized(lock) {
            if (wanted) return
            wanted = true
            thread = Thread(::superviseSafely, "hhf-supervisor").apply { isDaemon = true; start() }
        }
    }

    /** Stops the server and waits for it to go. */
    fun stop() {
        val t: Thread?
        val p: Process?
        synchronized(lock) {
            wanted = false
            t = thread
            p = process
            thread = null
            lock.notifyAll()
        }
        p?.let { terminate(it) }
        t?.interrupt()
        t?.join(stopGraceMs + 2_000)
        publish(ServerState.Stopped)
    }

    private fun stillWanted(): Boolean = synchronized(lock) { wanted }

    // An exception escaping a thread ends an Android app, so none may: being
    // interrupted is how stop() ends the loop, and anything else is logged.
    private fun superviseSafely() {
        try {
            supervise()
        } catch (_: InterruptedException) {
        } catch (e: Exception) {
            log("[app] supervisor stopped: $e")
            synchronized(lock) { wanted = false }
            publish(ServerState.Failed(-1, tail()))
        }
    }

    private fun supervise() {
        val crashes = mutableListOf<Long>()
        while (stillWanted()) {
            publish(ServerState.Starting)
            val announced = CompletableFuture<Listening?>()
            val p = try {
                spawn(announced)
            } catch (e: Exception) {
                log("[app] could not start the server: ${e.message}")
                publish(ServerState.Failed(-1, tail()))
                synchronized(lock) { wanted = false }
                return
            }
            synchronized(lock) {
                if (!wanted) {
                    terminate(p)
                    return
                }
                process = p
            }

            val alive = { stillWanted() && p.isAlive }
            val listening = try {
                announced.get(announceMs, TimeUnit.MILLISECONDS)
            } catch (e: InterruptedException) {
                throw e
            } catch (_: Exception) {
                null
            }
            val version = listening?.let { healthy(it.origin, alive) }
            if (listening != null && version != null && alive()) {
                publish(ServerState.Running(listening.origin, version))
            } else if (alive()) {
                // Up, but not saying where or not answering: as good as down.
                log(
                    if (listening == null) "[app] the server did not say where it is listening; restarting it"
                    else "[app] the server did not answer in time; restarting it",
                )
                terminate(p)
            }

            val code = try {
                p.waitFor()
            } catch (_: InterruptedException) {
                if (!stillWanted()) return
                continue
            }
            synchronized(lock) { process = null }
            if (!stillWanted()) return

            log("[app] server exited with status $code")
            crashes += clock()
            val delay = policy.nextDelay(crashes, clock())
            if (delay == null) {
                publish(ServerState.Failed(code, tail()))
                synchronized(lock) { wanted = false }
                return
            }
            publish(ServerState.Restarting(code, delay))
            synchronized(lock) {
                val until = clock() + delay
                while (wanted && clock() < until) {
                    try {
                        lock.wait((until - clock()).coerceAtLeast(1))
                    } catch (_: InterruptedException) {
                        if (!wanted) return
                    }
                }
            }
        }
    }

    private fun spawn(announced: CompletableFuture<Listening?>): Process {
        val l = launch()
        l.homeDir.mkdirs()
        l.cacheDir.mkdirs()
        l.dataFile.parentFile?.mkdirs()
        rollLog()
        val pb = ProcessBuilder(l.command())
            .directory(l.homeDir)
            .redirectErrorStream(true)
        pb.environment().putAll(l.environment())
        val p = pb.start()
        Thread({ pump(p, announced) }, "hhf-server-output").apply { isDaemon = true; start() }
        return p
    }

    /**
     * Copies what the server prints into the log until it exits, and hands
     * the line that says where it is listening to whoever is waiting for it.
     */
    private fun pump(p: Process, announced: CompletableFuture<Listening?>) {
        try {
            p.inputStream.bufferedReader().useLines { lines ->
                for (line in lines) {
                    log(line)
                    if (!announced.isDone) ListeningLine.parse(line)?.let { announced.complete(it) }
                }
            }
        } catch (_: Exception) {
            // The stream closes under the reader when the process is killed.
        } finally {
            announced.complete(null)
        }
    }

    private fun terminate(p: Process) {
        p.destroy()
        try {
            if (!p.waitFor(stopGraceMs, TimeUnit.MILLISECONDS)) {
                p.destroyForcibly()
                p.waitFor(2, TimeUnit.SECONDS)
            }
        } catch (_: InterruptedException) {
            p.destroyForcibly()
        }
    }

    private fun publish(s: ServerState) {
        state = s
        runCatching { onState(s) }
    }

    private fun rollLog() {
        synchronized(logFile) {
            logFile.parentFile?.mkdirs()
            if (logFile.length() > maxLogBytes) {
                val old = File(logFile.path + ".1")
                old.delete()
                logFile.renameTo(old)
            }
        }
    }

    private fun log(line: String) {
        synchronized(logFile) { runCatching { logFile.appendText(line + "\n") } }
    }

    /** The end of the log, for saying why the server is down. */
    fun tail(maxChars: Int = 4_000): String = synchronized(logFile) {
        runCatching {
            val text = logFile.readText()
            if (text.length > maxChars) text.substring(text.length - maxChars) else text
        }.getOrDefault("")
    }
}

/**
 * Servers left behind by an earlier run of the app — still holding the port
 * and the data file after the app was killed — found by their command line.
 */
object StaleServers {
    /** The pids in [procDir] (normally /proc) whose program is [binary]. */
    fun find(procDir: File, binary: File, self: Int = -1): List<Int> {
        val want = binary.absolutePath
        return procDir.listFiles().orEmpty().mapNotNull { dir ->
            val pid = dir.name.toIntOrNull() ?: return@mapNotNull null
            if (pid == self) return@mapNotNull null
            val argv0 = runCatching { File(dir, "cmdline").readBytes() }.getOrNull()
                ?.let { bytes -> String(bytes, Charsets.UTF_8).substringBefore('\u0000') }
            if (argv0 == want) pid else null
        }.sorted()
    }
}
