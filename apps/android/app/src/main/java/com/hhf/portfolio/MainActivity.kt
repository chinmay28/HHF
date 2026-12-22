package com.hhf.portfolio

import android.Manifest
import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.net.Uri
import android.net.http.SslError
import android.os.Build
import android.os.Bundle
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.MimeTypeMap
import android.webkit.RenderProcessGoneDetail
import android.webkit.SslErrorHandler
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import com.hhf.portfolio.core.AcceptTypes
import com.hhf.portfolio.core.AppConfig
import com.hhf.portfolio.core.AppMode
import com.hhf.portfolio.core.Navigation
import com.hhf.portfolio.core.NavigationPolicy
import com.hhf.portfolio.core.Origin
import com.hhf.portfolio.core.ServerState
import com.hhf.portfolio.core.Session

/**
 * The app: the tracker's own web client, in a web view, from whichever
 * server the settings name — the one on this phone, or one elsewhere.
 *
 * The page does everything; the app supplies what a browser would have and a
 * web view does not: a file picker for imports, Downloads for exports and
 * backups, another app for the PDF guide, and the phone's browser for links
 * that lead away.
 *
 * On this phone the app also signs the page in. It chose the server's
 * password, so it puts the session cookie in place before the first page
 * loads, and no sign-in screen is ever shown.
 */
class MainActivity : AppCompatActivity() {
    private lateinit var store: ConfigStore
    private lateinit var config: AppConfig
    private var mode: AppMode? = null

    /** The origin the web view is set up for; null until it is. */
    private var origin: Origin? = null

    private lateinit var web: WebView
    private lateinit var statusPanel: View
    private lateinit var statusText: TextView
    private lateinit var statusDetail: TextView
    private lateinit var statusProgress: ProgressBar
    private lateinit var statusButtons: View
    private lateinit var retryButton: View

    private var bridge: PageBridge? = null
    private var unobserve: (() -> Unit)? = null
    private var loaded = false
    private var pendingFiles: ValueCallback<Array<Uri>>? = null

    /** The page as it was before Android ended the app in the background, and where it was. */
    private var restoredWeb: Bundle? = null
    private var restoredOrigin: String? = null

    private val pickFiles = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val cb = pendingFiles ?: return@registerForActivityResult
        pendingFiles = null
        val data = result.data
        val uris = if (result.resultCode != RESULT_OK || data == null) {
            null
        } else {
            val clip = data.clipData
            if (clip != null && clip.itemCount > 0) Array(clip.itemCount) { clip.getItemAt(it).uri } else data.data?.let { arrayOf(it) }
        }
        cb.onReceiveValue(uris)
    }

    private val askNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        Screen.edgeToEdge(this)
        super.onCreate(savedInstanceState)
        store = ConfigStore(this)
        config = store.load()
        mode = config.effectiveMode(LocalServer.available(this))
        if (mode == null) {
            // Nothing to open: a build without the tracker and no server
            // named yet. Settings is where one is named.
            startActivity(Intent(this, SettingsActivity::class.java))
            finish()
            return
        }

        setContentView(R.layout.activity_main)
        web = findViewById(R.id.web)
        statusPanel = findViewById(R.id.status)
        statusText = findViewById(R.id.status_text)
        statusDetail = findViewById(R.id.status_detail)
        statusProgress = findViewById(R.id.status_progress)
        statusButtons = findViewById(R.id.status_buttons)
        retryButton = findViewById(R.id.retry)
        retryButton.setOnClickListener { retry() }
        findViewById<View>(R.id.settings).setOnClickListener { openSettings() }

        // The page lays itself out for the space it is given; the bars and
        // the keyboard are kept out of it.
        Screen.padForBars(this)

        // Back steps through the page's own history, then leaves the app.
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (loaded && web.canGoBack()) web.goBack() else finish()
            }
        })

        restoredWeb = savedInstanceState?.getBundle(STATE_WEB)
        restoredOrigin = savedInstanceState?.getString(STATE_ORIGIN)

        when (mode) {
            AppMode.ON_PHONE -> startOnPhone()
            else -> config.remoteOrigin().fold(
                onSuccess = { open(it) },
                onFailure = { showProblem(it.message ?: getString(R.string.cannot_reach, config.serverAddress), null, retry = false) },
            )
        }
    }

    override fun onResume() {
        super.onResume()
        if (mode != null) pickUpSettings()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        val o = origin ?: return
        if (!loaded) return
        // The page's history, so that coming back after Android ended the app
        // lands on the same screen of the tracker. Only for the same origin:
        // see load().
        val state = Bundle()
        if (web.saveState(state) != null) {
            outState.putBundle(STATE_WEB, state)
            outState.putString(STATE_ORIGIN, o.toString())
        }
    }

    /**
     * Applies what changed in Settings since this screen read them: stops
     * the tracker on the phone when the app has left it, and starts over on
     * the new origin.
     */
    private fun pickUpSettings() {
        val now = store.load()
        if (now == config) return
        val nowMode = now.effectiveMode(LocalServer.available(this))
        val changed = nowMode != mode || (nowMode == AppMode.REMOTE && now.remoteOrigin().getOrNull() != origin)
        config = now
        if (!changed) return
        if (mode == AppMode.ON_PHONE && nowMode != AppMode.ON_PHONE) LocalServer.stop(this)
        // The old page belongs to the other server; do not bring it back.
        loaded = false
        recreate()
    }

    override fun onDestroy() {
        unobserve?.invoke()
        bridge?.close()
        pendingFiles?.onReceiveValue(null)
        pendingFiles = null
        if (::web.isInitialized) {
            (web.parent as? ViewGroup)?.removeView(web)
            web.destroy()
        }
        // Leaving the app (not turning the phone, or being rebuilt for new
        // settings): the tracker on the phone goes too.
        if (isFinishing && mode == AppMode.ON_PHONE) LocalServer.stop(this)
        super.onDestroy()
    }

    // --- the tracker on this phone ---

    private fun startOnPhone() {
        if (!LocalServer.available(this)) {
            showProblem(getString(R.string.server_unavailable), null, retry = false)
            return
        }
        // Asked once; Android does not show the question again after a refusal.
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            askNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        showWaiting(getString(R.string.starting_server))
        unobserve = LocalServer.observe { s -> runOnUiThread { onServerState(s) } }
        LocalServer.start(this)
    }

    private fun onServerState(s: ServerState) {
        if (isFinishing || isDestroyed) return
        when (s) {
            is ServerState.Running -> when {
                origin == null -> signIn(s.origin) { open(s.origin) }
                // It came back on another port, so as another origin: the
                // web view, its bridge and its cookie are all for the old one.
                origin != s.origin -> {
                    loaded = false
                    recreate()
                }
                !loaded -> load()
                else -> hideStatus()
            }
            is ServerState.Starting -> if (!loaded) showWaiting(getString(R.string.starting_server))
            is ServerState.Restarting -> showWaiting(getString(R.string.restarting_server))
            is ServerState.Failed -> showProblem(getString(R.string.server_failed), s.logTail.takeLast(3_000), retry = true)
            is ServerState.Stopped -> Unit
        }
    }

    /**
     * Puts the session cookie for the server on this phone into the web
     * view's cookie store, then calls [then]. The cookie is the one the
     * server's own sign-in would set, made from the password only the app
     * knows.
     */
    private fun signIn(o: Origin, then: () -> Unit) {
        val cookies = CookieManager.getInstance()
        cookies.setAcceptCookie(true)
        cookies.setCookie(o.url("/"), Session.cookie(LocalServer.password(this))) {
            cookies.flush()
            if (!isFinishing && !isDestroyed) then()
        }
    }

    private fun retry() {
        if (mode == AppMode.ON_PHONE && LocalServer.state !is ServerState.Running) {
            showWaiting(getString(R.string.starting_server))
            LocalServer.restart(this)
        } else {
            load()
        }
    }

    // --- the web view ---

    private fun open(o: Origin) {
        origin = o
        setUpWebView(o)
        load()
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun setUpWebView(o: Origin) {
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            builtInZoomControls = false
            // The page is laid out for the phone (its viewport tag says
            // device-width); overview mode would instead zoom out to
            // whatever is widest on it.
            loadWithOverviewMode = false
            useWideViewPort = true
        }
        web.settings.userAgentString = web.settings.userAgentString + " HHFPortfolioApp/" + BuildConfig.VERSION_NAME

        bridge = PageBridge(this, o, ::openSettings).also { it.install(web) }

        web.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean =
                route(request.url.toString())

            override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
                bridge?.onPageStarted(view, url)
            }

            override fun onPageFinished(view: WebView, url: String) {
                if (o.contains(url) && statusButtons.visibility != View.VISIBLE) {
                    loaded = true
                    hideStatus()
                }
            }

            override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                if (!request.isForMainFrame) return
                loaded = false
                showProblem(getString(R.string.cannot_reach, o.toString()), error.description?.toString(), retry = true)
            }

            // A certificate the phone does not trust is refused, not clicked through.
            override fun onReceivedSslError(view: WebView, handler: SslErrorHandler, error: SslError) {
                handler.cancel()
                loaded = false
                showProblem(getString(R.string.bad_certificate, o.toString()), null, retry = true)
            }

            // Android took the page's process back, or it crashed. The view
            // is dead with it; saying so (true) keeps the app alive, and the
            // screen is built again with a new one.
            override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                loaded = false
                recreate()
                return true
            }
        }

        web.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
                pendingFiles?.onReceiveValue(null)
                pendingFiles = callback
                val types = AcceptTypes.mimeTypes(params.acceptTypes.orEmpty().toList()) {
                    MimeTypeMap.getSingleton().getMimeTypeFromExtension(it)
                }
                val intent = Intent(Intent.ACTION_GET_CONTENT).apply {
                    addCategory(Intent.CATEGORY_OPENABLE)
                    type = types.singleOrNull() ?: "*/*"
                    if (types.size > 1) putExtra(Intent.EXTRA_MIME_TYPES, types.toTypedArray())
                    if (params.mode == FileChooserParams.MODE_OPEN_MULTIPLE) putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
                }
                return try {
                    pickFiles.launch(intent)
                    true
                } catch (_: ActivityNotFoundException) {
                    pendingFiles = null
                    false
                }
            }
        }

        // Whatever the page offers as an ordinary download rather than
        // through HHFAndroid: an export, the backup, the guide.
        web.setDownloadListener { url, _, contentDisposition, mime, _ ->
            when {
                o.contains(url) -> Downloads.fetch(this, o, url, contentDisposition, mime)
                url.startsWith("http://") || url.startsWith("https://") -> openExternally(url)
                // A blob: or data: address, which nothing outside the page can read.
                else -> Toast.makeText(this, R.string.cannot_save_here, Toast.LENGTH_LONG).show()
            }
        }
    }

    private fun load() {
        val o = origin ?: return
        showWaiting(getString(R.string.connecting, o.toString()))
        // Where the page was before Android ended the app, if that was on
        // this origin. Used once; anything later is an ordinary reload.
        val saved = restoredWeb.takeIf { restoredOrigin == o.toString() }
        restoredWeb = null
        restoredOrigin = null
        if (saved != null && web.restoreState(saved) != null) return
        val current = web.url
        if (current != null && o.contains(current)) web.reload() else web.loadUrl(o.url("/"))
    }

    /** Where a navigation goes; true when the web view must not follow it. */
    private fun route(url: String): Boolean {
        val o = origin ?: return true
        return when (NavigationPolicy.decide(o, url)) {
            Navigation.IN_APP -> false
            Navigation.EXTERNAL -> {
                openExternally(url)
                true
            }
            Navigation.BLOCK -> true
        }
    }

    private fun openExternally(url: String) {
        try {
            startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)).addCategory(Intent.CATEGORY_BROWSABLE))
        } catch (_: ActivityNotFoundException) {
            Toast.makeText(this, R.string.no_app_for_link, Toast.LENGTH_SHORT).show()
        }
    }

    private fun openSettings() {
        startActivity(Intent(this, SettingsActivity::class.java))
    }

    // --- the panel in front of the page ---

    private fun showWaiting(text: String) {
        statusPanel.visibility = View.VISIBLE
        statusProgress.visibility = View.VISIBLE
        statusText.text = text
        statusDetail.visibility = View.GONE
        statusButtons.visibility = View.GONE
    }

    private fun showProblem(text: String, detail: String?, retry: Boolean) {
        statusPanel.visibility = View.VISIBLE
        statusProgress.visibility = View.GONE
        statusText.text = text
        statusDetail.text = detail.orEmpty()
        statusDetail.visibility = if (detail.isNullOrBlank()) View.GONE else View.VISIBLE
        statusButtons.visibility = View.VISIBLE
        retryButton.visibility = if (retry) View.VISIBLE else View.GONE
        web.visibility = View.INVISIBLE
    }

    private fun hideStatus() {
        statusPanel.visibility = View.GONE
        web.visibility = View.VISIBLE
    }

    private companion object {
        const val STATE_WEB = "web"
        const val STATE_ORIGIN = "origin"
    }
}
