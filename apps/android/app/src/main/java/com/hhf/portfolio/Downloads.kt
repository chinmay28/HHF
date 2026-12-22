package com.hhf.portfolio

import android.Manifest
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.Handler
import android.os.Looper
import android.provider.MediaStore
import android.webkit.CookieManager
import android.webkit.MimeTypeMap
import android.widget.Toast
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import com.hhf.portfolio.core.FileNames
import com.hhf.portfolio.core.Origin
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicInteger

/**
 * Putting files into the phone's Downloads, in an "HHF Portfolio" folder,
 * and telling the person where they went.
 *
 * Through MediaStore, which from Android 10 lets an app add to Downloads
 * without asking for any storage permission.
 */
object Downloads {
    private const val FOLDER = "HHF Portfolio"
    private val pool = Executors.newFixedThreadPool(2)
    private val notificationIds = AtomicInteger(100)
    private val main = Handler(Looper.getMainLooper())

    /** A file as it ended up in Downloads. */
    class Saved(val name: String, val uri: Uri, val mime: String)

    /**
     * Copies [source] into Downloads as [name] and reports what it was called
     * there (Android adds " (1)" to a name already taken). Blocks; a file
     * that could not be written whole is removed again.
     */
    fun save(context: Context, source: InputStream, name: String, mime: String?): Saved {
        val resolver = context.contentResolver
        val safe = FileNames.sanitize(name)
        val type = mimeFor(safe, mime)
        val values = ContentValues().apply {
            put(MediaStore.Downloads.DISPLAY_NAME, safe)
            put(MediaStore.Downloads.MIME_TYPE, type)
            put(MediaStore.Downloads.RELATIVE_PATH, "${Environment.DIRECTORY_DOWNLOADS}/$FOLDER")
            put(MediaStore.Downloads.IS_PENDING, 1)
        }
        val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
            ?: throw IOException("Downloads refused the file")
        try {
            val out = resolver.openOutputStream(uri) ?: throw IOException("cannot write to Downloads")
            try {
                source.copyTo(out, 256 * 1024)
            } finally {
                out.close()
            }
            resolver.update(uri, ContentValues().apply { put(MediaStore.Downloads.IS_PENDING, 0) }, null, null)
        } catch (e: Exception) {
            resolver.delete(uri, null, null)
            throw e
        }
        val stored = resolver.query(uri, arrayOf(MediaStore.Downloads.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) c.getString(0) else null
        }
        return Saved(stored ?: safe, uri, type)
    }

    /** The type to file [name] under: the one given, unless it says nothing. */
    fun mimeFor(name: String, given: String?): String {
        val g = given?.substringBefore(';')?.trim()
        if (!g.isNullOrEmpty() && g != "application/octet-stream") return g
        val ext = name.substringAfterLast('.', "").lowercase()
        return MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext) ?: "application/octet-stream"
    }

    /**
     * Says a file was saved: a passing message, and a notification that
     * stays, with a tap to open the file. The notification shows only if the
     * person allowed notifications; the message shows either way.
     */
    fun announce(context: Context, saved: Saved) {
        val app = context.applicationContext
        toast(app, app.getString(R.string.saved_to_downloads, saved.name))
        if (!mayNotify(app)) return
        val view = Intent(Intent.ACTION_VIEW)
            .setDataAndType(saved.uri, saved.mime)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        val id = notificationIds.incrementAndGet()
        val open = PendingIntent.getActivity(app, id, view, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val notification = NotificationCompat.Builder(app, HhfApp.CHANNEL_FILES)
            .setSmallIcon(R.drawable.ic_stat_hhf)
            .setColor(app.getColor(R.color.hhf_teal))
            .setContentTitle(app.getString(R.string.saved_title))
            .setContentText(saved.name)
            .setContentIntent(open)
            .addAction(0, app.getString(R.string.open_file), open)
            .setAutoCancel(true)
            .build()
        runCatching { app.getSystemService(NotificationManager::class.java).notify(id, notification) }
    }

    /**
     * Downloads [url] — on the tracker's own [origin], never anywhere else —
     * with the web view's session cookie, in the background. This is what
     * happens to a link the page did not hand over through the bridge: an
     * export or the backup opened as an ordinary download. Redirects are
     * followed only within the origin, so the cookie never leaves it.
     */
    fun fetch(context: Context, origin: Origin, url: String, contentDisposition: String?, mime: String?) {
        val app = context.applicationContext
        var name = FileNames.forDownload(contentDisposition, url)
        if (!origin.contains(url)) {
            toast(app, app.getString(R.string.save_failed, name, "it is not on the tracker's server"))
            return
        }
        val id = notificationIds.incrementAndGet()
        val nm = app.getSystemService(NotificationManager::class.java)
        pool.execute {
            try {
                val conn = open(origin, url)
                try {
                    name = FileNames.forDownload(conn.getHeaderField("Content-Disposition") ?: contentDisposition, conn.url.toString())
                    if (mayNotify(app)) {
                        val progress = NotificationCompat.Builder(app, HhfApp.CHANNEL_FILES)
                            .setSmallIcon(android.R.drawable.stat_sys_download)
                            .setContentTitle(app.getString(R.string.downloading, name))
                            .setOngoing(true)
                            .setProgress(0, 0, true)
                        runCatching { nm.notify(id, progress.build()) }
                    }
                    val saved = conn.inputStream.use { save(app, it, name, mime ?: conn.contentType) }
                    announce(app, saved)
                } finally {
                    conn.disconnect()
                }
            } catch (e: Exception) {
                toast(app, app.getString(R.string.save_failed, name, e.message ?: e.javaClass.simpleName))
            } finally {
                runCatching { nm.cancel(id) }
            }
        }
    }

    private fun open(origin: Origin, start: String): HttpURLConnection {
        var url = start
        repeat(5) {
            val conn = URL(url).openConnection() as HttpURLConnection
            conn.instanceFollowRedirects = false
            conn.connectTimeout = 15_000
            conn.readTimeout = 60_000
            CookieManager.getInstance().getCookie(url)?.let { conn.setRequestProperty("Cookie", it) }
            val code = conn.responseCode
            if (code in 300..399) {
                val next = conn.getHeaderField("Location")?.let { URL(URL(url), it).toString() }
                conn.disconnect()
                if (next == null || !origin.contains(next)) throw IOException("the server sent the download elsewhere")
                url = next
                return@repeat
            }
            if (code !in 200..299) {
                conn.disconnect()
                throw IOException("the server answered $code")
            }
            return conn
        }
        throw IOException("too many redirects")
    }

    private fun mayNotify(context: Context): Boolean =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED

    /** A passing message, from any thread. */
    fun toast(context: Context, text: String) {
        main.post { Toast.makeText(context.applicationContext, text, Toast.LENGTH_LONG).show() }
    }
}
