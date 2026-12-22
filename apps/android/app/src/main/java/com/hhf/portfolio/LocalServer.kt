package com.hhf.portfolio

import android.content.Context
import android.content.Intent
import android.os.Process
import android.os.SystemClock
import androidx.core.content.ContextCompat
import com.hhf.portfolio.core.Health
import com.hhf.portfolio.core.PortPolicy
import com.hhf.portfolio.core.ServerLaunch
import com.hhf.portfolio.core.ServerState
import com.hhf.portfolio.core.ServerSupervisor
import com.hhf.portfolio.core.SessionSecret
import com.hhf.portfolio.core.StaleServers
import java.io.File
import java.util.concurrent.CopyOnWriteArraySet

/**
 * The tracker on the phone: where its binary and files are, and the one
 * supervisor that runs it. [ServerService] owns the supervisor's lifetime;
 * screens watch its state through [observe].
 */
object LocalServer {
    private const val BINARY = "libhhf.so"

    /**
     * The server, where this build has one and Android installed it as a
     * file that can be run: a thin-client build, or a phone whose processor
     * the build has no server for, has none.
     */
    fun binary(context: Context): File? =
        File(context.applicationInfo.nativeLibraryDir, BINARY).takeIf { BuildConfig.HAS_SERVER && it.canExecute() }

    fun available(context: Context): Boolean = binary(context) != null

    /** The record. The server keeps the previous version beside it as hhf.json.bak. */
    fun dataFile(context: Context) = File(context.filesDir, "hhf.json")

    private fun logFile(context: Context) = File(context.filesDir, "logs/server.log")

    /**
     * The server's password, which is the app's secret and nobody else's:
     * made on first use and kept in the app's private files.
     */
    fun password(context: Context): String =
        SessionSecret.loadOrCreate(File(context.filesDir, "session-secret"))

    private val listeners = CopyOnWriteArraySet<(ServerState) -> Unit>()

    @Volatile
    private var supervisor: ServerSupervisor? = null

    val state: ServerState get() = supervisor?.state ?: ServerState.Stopped

    /** Calls [listener] now and on every change, on the thread that changed it. */
    fun observe(listener: (ServerState) -> Unit): () -> Unit {
        listeners += listener
        listener(state)
        return { listeners -= listener }
    }

    /** Starts the server if it is not running. Call with the app in the foreground. */
    fun start(context: Context) {
        ContextCompat.startForegroundService(context, Intent(context, ServerService::class.java))
    }

    /** Stops the server and starts it afresh. Call with the app in the foreground. */
    fun restart(context: Context) {
        ContextCompat.startForegroundService(
            context,
            Intent(context, ServerService::class.java).setAction(ServerService.ACTION_RESTART),
        )
    }

    fun stop(context: Context) {
        context.stopService(Intent(context, ServerService::class.java))
    }

    // --- for ServerService ---

    /**
     * A supervisor for this app's server. [dnsServers] is asked at every
     * start for the servers of the network the phone is on then, and
     * [onLaunch] is told which ones the server was started with.
     */
    internal fun createSupervisor(
        context: Context,
        dnsServers: () -> List<String>,
        onLaunch: (List<String>) -> Unit,
    ): ServerSupervisor {
        val app = context.applicationContext
        return ServerSupervisor(
            launch = {
                val dns = dnsServers()
                onLaunch(dns)
                ServerLaunch(
                    binary = binary(app) ?: error("no server binary in this build"),
                    dataFile = dataFile(app),
                    homeDir = app.filesDir,
                    cacheDir = File(app.cacheDir, "hhf"),
                    port = PortPolicy.choose(),
                    password = password(app),
                    dnsServers = dns,
                    certDirs = ServerLaunch.ANDROID_CERT_DIRS,
                )
            },
            logFile = logFile(app),
            onState = { s -> listeners.forEach { runCatching { it(s) } } },
            healthy = { origin, alive ->
                Health.await(timeoutMs = 30_000, stillWanted = alive) { Health.probe(origin) }
            },
        ).also { supervisor = it }
    }

    internal fun clearSupervisor(s: ServerSupervisor) {
        if (supervisor !== s) return
        supervisor = null
        listeners.forEach { runCatching { it(ServerState.Stopped) } }
    }

    /**
     * Ends servers an earlier run of the app left behind (the app killed, its
     * child not), and waits for them to go: one still alive would hold the
     * port, sending the new server to another, and would have the data file
     * open beside it.
     */
    internal fun killStale(context: Context) {
        val bin = binary(context) ?: return
        val stale = StaleServers.find(File("/proc"), bin, self = Process.myPid())
        if (stale.isEmpty()) return
        stale.forEach { Process.sendSignal(it, SIGTERM) }
        if (!gone(stale, withinMs = 3_000)) {
            stale.forEach { Process.killProcess(it) }
            gone(stale, withinMs = 1_000)
        }
    }

    private fun gone(pids: List<Int>, withinMs: Long): Boolean {
        val deadline = SystemClock.elapsedRealtime() + withinMs
        while (pids.any { File("/proc/$it").exists() }) {
            if (SystemClock.elapsedRealtime() >= deadline) return false
            Thread.sleep(50)
        }
        return true
    }

    private const val SIGTERM = 15
}
