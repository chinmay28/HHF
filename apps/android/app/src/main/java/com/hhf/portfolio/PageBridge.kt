package com.hhf.portfolio

import android.annotation.SuppressLint
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.webkit.WebView
import androidx.appcompat.app.AppCompatActivity
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.WebMessageCompat
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import com.hhf.portfolio.core.BridgeRequest
import com.hhf.portfolio.core.Origin
import org.json.JSONObject
import java.util.concurrent.Executors

/**
 * What the app adds to the tracker's page: `HHFAndroid`, with `saveFile`,
 * `openFile`, `appVersion` and `openSettings`.
 *
 * It is made of two parts, both given to the tracker's [origin] alone:
 * assets/hhf-bridge.js, run before the page's own scripts, which defines
 * `HHFAndroid`; and a message port that script talks through, which lands in
 * [onPostMessage]. The web view itself checks which page each of them is
 * for, so a page from anywhere else — or a frame inside the tracker's page —
 * has neither. (An object added with addJavascriptInterface would be handed
 * to every page and frame the web view ever shows.)
 */
class PageBridge(
    private val activity: AppCompatActivity,
    private val origin: Origin,
    private val onOpenSettings: () -> Unit,
) : WebViewCompat.WebMessageListener {

    private val main = Handler(Looper.getMainLooper())

    // Decoding a file and writing it out is kept off the main thread, and
    // done one file at a time, in the order the page asked.
    private val io = Executors.newSingleThreadExecutor()

    /** Whether this web view can carry the bridge at all (WebView 82 and later). */
    val supported: Boolean
        get() = WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)

    private val needsLateInjection: Boolean
        get() = !WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)

    @SuppressLint("RequiresFeature")
    fun install(web: WebView) {
        if (!supported) return
        val rules = setOf(origin.withPort)
        WebViewCompat.addWebMessageListener(web, PORT_NAME, rules, this)
        if (!needsLateInjection) WebViewCompat.addDocumentStartJavaScript(web, script(), rules)
    }

    /**
     * For web views that cannot run a script at document start: run it as
     * the page starts instead, which is early but not guaranteed to be first.
     */
    fun onPageStarted(web: WebView, url: String) {
        if (supported && needsLateInjection && origin.contains(url)) web.evaluateJavascript(script(), null)
    }

    private fun script(): String {
        val js = activity.assets.open("hhf-bridge.js").bufferedReader().use { it.readText() }
        return js.replace("\"__HHF_APP_VERSION__\"", JSONObject.quote(BuildConfig.VERSION_NAME))
    }

    override fun onPostMessage(
        view: WebView,
        message: WebMessageCompat,
        sourceOrigin: Uri,
        isMainFrame: Boolean,
        replyProxy: JavaScriptReplyProxy,
    ) {
        // The web view has already matched the page against the origin; this
        // is the same question asked a second time, in the app's own terms.
        if (!isMainFrame || !origin.contains(sourceOrigin.toString())) return
        val text = message.data ?: return
        io.execute { handle(text) }
    }

    private fun handle(text: String) {
        val request = BridgeRequest.parse(text).getOrElse {
            Log.w(TAG, "refused a message from the page: ${it.message}")
            return
        }
        when (request) {
            is BridgeRequest.SaveFile -> try {
                val saved = request.file.bytes.inputStream().use {
                    Downloads.save(activity, it, request.file.name, request.file.mime)
                }
                Downloads.announce(activity, saved)
            } catch (e: Exception) {
                Downloads.toast(activity, activity.getString(R.string.save_failed, request.file.name, e.message ?: e.javaClass.simpleName))
            }
            is BridgeRequest.OpenFile -> FileOpener.open(activity, request.file)
            BridgeRequest.OpenSettings -> main.post(onOpenSettings)
        }
    }

    fun close() {
        io.shutdown()
    }

    private companion object {
        const val TAG = "HhfBridge"

        /** The message port's name in the page; the script wraps it and the page never uses it directly. */
        const val PORT_NAME = "HHFAndroidPort"
    }
}
