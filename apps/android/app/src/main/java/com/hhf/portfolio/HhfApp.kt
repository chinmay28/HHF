package com.hhf.portfolio

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager

/** Sets up the two kinds of notification the app shows, once per process. */
class HhfApp : Application() {
    override fun onCreate() {
        super.onCreate()
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_SERVER, getString(R.string.channel_server), NotificationManager.IMPORTANCE_LOW)
                .apply { setShowBadge(false) },
        )
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_FILES, getString(R.string.channel_files), NotificationManager.IMPORTANCE_LOW),
        )
    }

    companion object {
        /** "The tracker is running on this phone", for as long as it is. */
        const val CHANNEL_SERVER = "server"

        /** "Saved to Downloads", with a button to open the file. */
        const val CHANNEL_FILES = "files"
    }
}
