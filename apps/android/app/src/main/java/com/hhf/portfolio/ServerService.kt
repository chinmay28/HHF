package com.hhf.portfolio

import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import com.hhf.portfolio.core.DnsServers
import com.hhf.portfolio.core.ServerState
import com.hhf.portfolio.core.ServerSupervisor
import java.util.concurrent.Executors

/**
 * Runs the tracker on the phone for as long as the app is open.
 *
 * In the foreground, with a notification saying so, so that Android does not
 * stop the server the moment the app is left for a PDF viewer, a file picker
 * or the browser. It is started by the main screen and stopped when that
 * screen is closed or the app is swiped away; nothing brings it back by
 * itself, because nothing needs the tracker while nobody is looking at it.
 *
 * It also starts the server again when the phone moves to a network with
 * other DNS servers, which the server can only be told at its start.
 */
class ServerService : Service() {
    // Starting and stopping wait on a process, so neither happens on the
    // main thread; one thread, so they happen in the order asked.
    private val work = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())

    /** Touched only on the [work] thread. */
    private var supervisor: ServerSupervisor? = null
    private var dns: DnsWatcher? = null

    /** The DNS servers the running server was started with. */
    @Volatile
    private var launchedDns: List<String> = emptyList()

    private val checkDns = Runnable { restartIfDnsChanged() }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (!goForeground() || !LocalServer.available(this)) {
            stopSelf()
            return START_NOT_STICKY
        }
        val watcher = dns ?: DnsWatcher(this) { scheduleDnsCheck() }.also {
            it.start()
            dns = it
        }
        val restart = intent?.action == ACTION_RESTART
        work.execute {
            val current = supervisor
            if (current != null && restart) {
                current.stop()
                LocalServer.clearSupervisor(current)
                supervisor = null
            }
            if (supervisor == null) {
                LocalServer.killStale(this)
                supervisor = LocalServer
                    .createSupervisor(this, dnsServers = { watcher.servers }, onLaunch = { launchedDns = it })
                    .also { it.start() }
            } else if (supervisor?.running != true) {
                // It gave up after failing repeatedly; being asked again is a reason to try again.
                supervisor?.start()
            }
        }
        return START_NOT_STICKY
    }

    /** Swiped away from recents: the server goes with the app. */
    override fun onTaskRemoved(rootIntent: Intent?) {
        stopSelf()
    }

    override fun onDestroy() {
        main.removeCallbacks(checkDns)
        dns?.stop()
        dns = null
        // stop() waits for the server to finish what it was doing.
        work.execute {
            val s = supervisor
            supervisor = null
            s?.stop()
            s?.let { LocalServer.clearSupervisor(it) }
        }
        work.shutdown()
        super.onDestroy()
    }

    /**
     * A network change arrives as several reports in quick succession; wait
     * for them to settle before deciding anything.
     */
    private fun scheduleDnsCheck() {
        main.removeCallbacks(checkDns)
        main.postDelayed(checkDns, DNS_SETTLE_MS)
    }

    private fun restartIfDnsChanged() {
        val now = dns?.servers ?: return
        when (LocalServer.state) {
            is ServerState.Running -> if (DnsServers.changed(launchedDns, now)) {
                Log.i(TAG, "the network's DNS servers changed; restarting the server")
                work.execute {
                    val s = supervisor ?: return@execute
                    s.stop()
                    s.start()
                }
            }
            // Mid-start: it may or may not have read the new servers. Look again shortly.
            is ServerState.Starting, is ServerState.Restarting -> scheduleDnsCheck()
            // Not running: the next start asks for the servers afresh.
            is ServerState.Stopped, is ServerState.Failed -> Unit
        }
    }

    /**
     * Whether the service is now in the foreground. Android refuses when the
     * app is not on screen, which cannot happen for a start from the main
     * screen; if it ever does, the service stops rather than run unannounced.
     */
    private fun goForeground(): Boolean = try {
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE else 0
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification(), type)
        true
    } catch (e: Exception) {
        Log.w(TAG, "could not run in the foreground: $e")
        false
    }

    private fun notification(): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE,
        )
        val text = getString(R.string.notify_server_local)
        return NotificationCompat.Builder(this, HhfApp.CHANNEL_SERVER)
            .setSmallIcon(R.drawable.ic_stat_hhf)
            .setColor(getColor(R.color.hhf_teal))
            .setContentTitle(getString(R.string.notify_server_running))
            .setContentText(text)
            .setStyle(NotificationCompat.BigTextStyle().bigText(text))
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .build()
    }

    companion object {
        const val ACTION_RESTART = "com.hhf.portfolio.RESTART_SERVER"
        private const val TAG = "HhfServer"
        private const val NOTIFICATION_ID = 1
        private const val DNS_SETTLE_MS = 2_000L
    }
}
