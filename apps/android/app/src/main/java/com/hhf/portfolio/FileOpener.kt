package com.hhf.portfolio

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.os.Handler
import android.os.Looper
import androidx.core.content.FileProvider
import com.hhf.portfolio.core.BridgeFile
import java.io.File

/**
 * Showing a file the page handed over in whichever app opens its type — the
 * investor guide in a PDF viewer, which a web view cannot do itself.
 *
 * The file is written to the app's cache and lent to the other app through a
 * FileProvider, readable for that one viewing; nothing is made public.
 */
object FileOpener {
    private const val FOLDER = "opened"
    private const val KEEP_MS = 24 * 60 * 60 * 1000L
    private val main = Handler(Looper.getMainLooper())

    /**
     * Writes [file] out and opens it. Blocks while writing; call it off the
     * main thread. With no app for the type, the file goes to Downloads
     * instead, so that it is at least somewhere the person can find it.
     */
    fun open(activity: Activity, file: BridgeFile) {
        val mime = Downloads.mimeFor(file.name, file.mime)
        val target = try {
            val dir = File(activity.cacheDir, FOLDER).apply { mkdirs() }
            clearOld(dir)
            File(dir, file.name).also { it.writeBytes(file.bytes) }
        } catch (e: Exception) {
            Downloads.toast(activity, activity.getString(R.string.open_failed, file.name, e.message ?: e.javaClass.simpleName))
            return
        }
        val uri = FileProvider.getUriForFile(activity, "${activity.packageName}.files", target)
        val view = Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, mime)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        main.post {
            if (activity.isFinishing || activity.isDestroyed) return@post
            try {
                activity.startActivity(view)
            } catch (_: ActivityNotFoundException) {
                saveInstead(activity, file, mime)
            }
        }
    }

    private fun saveInstead(activity: Activity, file: BridgeFile, mime: String) {
        val app = activity.applicationContext
        Thread {
            try {
                val saved = file.bytes.inputStream().use { Downloads.save(app, it, file.name, mime) }
                Downloads.toast(app, app.getString(R.string.no_app_for_file, saved.name))
            } catch (e: Exception) {
                Downloads.toast(app, app.getString(R.string.open_failed, file.name, e.message ?: e.javaClass.simpleName))
            }
        }.start()
    }

    /** Yesterday's files have been looked at; today's may still be open in a viewer. */
    private fun clearOld(dir: File) {
        val cutoff = System.currentTimeMillis() - KEEP_MS
        dir.listFiles()?.forEach { if (it.lastModified() < cutoff) it.delete() }
    }
}
