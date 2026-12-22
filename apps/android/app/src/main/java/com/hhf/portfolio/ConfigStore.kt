package com.hhf.portfolio

import android.content.Context
import android.content.SharedPreferences
import com.hhf.portfolio.core.AppConfig
import com.hhf.portfolio.core.AppMode

/**
 * The app's two settings — which mode, and the server's address — in shared
 * preferences. Everything about the portfolio itself is the tracker's, not
 * the app's, and is not kept here.
 */
class ConfigStore(context: Context) {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(FILE, Context.MODE_PRIVATE)

    fun load(): AppConfig = AppConfig(
        mode = when (prefs.getString(KEY_MODE, null)) {
            MODE_ON_PHONE -> AppMode.ON_PHONE
            MODE_REMOTE -> AppMode.REMOTE
            else -> null
        },
        serverAddress = prefs.getString(KEY_ADDRESS, "") ?: "",
    )

    fun save(c: AppConfig) {
        prefs.edit()
            .putString(KEY_MODE, when (c.mode) {
                AppMode.ON_PHONE -> MODE_ON_PHONE
                AppMode.REMOTE -> MODE_REMOTE
                null -> null
            })
            .putString(KEY_ADDRESS, c.serverAddress)
            .apply()
    }

    private companion object {
        const val FILE = "hhf"
        const val KEY_MODE = "mode"
        const val KEY_ADDRESS = "server_address"
        const val MODE_ON_PHONE = "on_phone"
        const val MODE_REMOTE = "remote"
    }
}
