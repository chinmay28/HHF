package com.hhf.portfolio

import android.view.View
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat

/**
 * How both screens sit on the display: edge to edge, with teal behind the
 * status and navigation bars in light and dark alike.
 *
 * From Android 15 an app no longer gets to colour the bars; it draws under
 * them. So the window's background is teal (themes.xml), each screen's
 * content is padded to stay clear of the bars, the cutout and the keyboard,
 * and what shows behind the bars is the window.
 */
object Screen {
    /** Call before `super.onCreate`: draw under the bars, with light icons on them. */
    fun edgeToEdge(activity: ComponentActivity) {
        val teal = activity.getColor(R.color.hhf_teal)
        activity.enableEdgeToEdge(SystemBarStyle.dark(teal), SystemBarStyle.dark(teal))
    }

    /** Call after `setContentView`: keep the content out from under the bars. */
    fun padForBars(activity: ComponentActivity) {
        val content = activity.findViewById<View>(android.R.id.content)
        ViewCompat.setOnApplyWindowInsetsListener(content) { v, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout() or WindowInsetsCompat.Type.ime(),
            )
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            WindowInsetsCompat.CONSUMED
        }
    }
}
