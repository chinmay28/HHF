package com.hhf.portfolio

import android.content.Intent
import android.os.Bundle
import android.view.View
import android.view.inputmethod.EditorInfo
import android.widget.Button
import android.widget.RadioButton
import android.widget.RadioGroup
import android.widget.TextView
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AppCompatActivity
import androidx.core.widget.doAfterTextChanged
import com.google.android.material.appbar.MaterialToolbar
import com.google.android.material.textfield.TextInputEditText
import com.google.android.material.textfield.TextInputLayout
import com.hhf.portfolio.core.AppConfig
import com.hhf.portfolio.core.AppMode
import com.hhf.portfolio.core.Health
import com.hhf.portfolio.core.Origin
import com.hhf.portfolio.core.ServerAddress
import com.hhf.portfolio.core.ServerState
import kotlin.concurrent.thread

/**
 * The app's own settings: whether the tracker runs on this phone or on a
 * server, and which server. It also says where the record is kept and lets
 * the tracker on the phone be restarted. Everything about the portfolio
 * itself is in the tracker's own pages.
 *
 * Nothing is saved until Save, and a server is saved only once it has
 * answered as an HHF server; the main screen picks the change up when it
 * comes back to the front.
 */
class SettingsActivity : AppCompatActivity() {
    private lateinit var store: ConfigStore
    private var canRunHere = false

    private lateinit var modeGroup: RadioGroup
    private lateinit var addressLayout: TextInputLayout
    private lateinit var address: TextInputEditText
    private lateinit var save: Button
    private lateinit var checking: TextView
    private lateinit var phoneSection: View
    private lateinit var serverStatus: TextView
    private lateinit var dataLocation: TextView

    private var unobserve: (() -> Unit)? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        Screen.edgeToEdge(this)
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_settings)
        Screen.padForBars(this)
        findViewById<MaterialToolbar>(R.id.toolbar).setNavigationOnClickListener { leave() }
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() = leave()
        })

        store = ConfigStore(this)
        canRunHere = LocalServer.available(this)
        val config = store.load()

        modeGroup = findViewById(R.id.mode)
        addressLayout = findViewById(R.id.address_layout)
        address = findViewById(R.id.address)
        save = findViewById(R.id.save)
        checking = findViewById(R.id.checking)
        phoneSection = findViewById(R.id.phone_section)
        serverStatus = findViewById(R.id.server_status)
        dataLocation = findViewById(R.id.data_location)

        if (!canRunHere) {
            findViewById<RadioButton>(R.id.mode_phone).isEnabled = false
            findViewById<TextView>(R.id.mode_phone_body).setText(R.string.server_unavailable)
        }
        findViewById<TextView>(R.id.version).text = getString(R.string.version_line, BuildConfig.VERSION_NAME)
        findViewById<Button>(R.id.restart).setOnClickListener { LocalServer.restart(this) }

        if (savedInstanceState == null) {
            address.setText(config.serverAddress)
            val shown = config.effectiveMode(canRunHere) ?: if (canRunHere) AppMode.ON_PHONE else AppMode.REMOTE
            modeGroup.check(if (shown == AppMode.ON_PHONE) R.id.mode_phone else R.id.mode_remote)
        }
        modeGroup.setOnCheckedChangeListener { _, _ -> showForChoice() }
        address.doAfterTextChanged { addressLayout.error = null }
        address.setOnEditorActionListener { _, action, _ ->
            if (action == EditorInfo.IME_ACTION_DONE) save()
            false
        }
        save.setOnClickListener { save() }
        showForChoice()
    }

    override fun onStart() {
        super.onStart()
        unobserve = LocalServer.observe { s -> runOnUiThread { serverStatus.text = describe(s) } }
    }

    override fun onStop() {
        unobserve?.invoke()
        unobserve = null
        super.onStop()
    }

    /**
     * Back, without saving. Opened from the launcher shortcut this screen is
     * alone in the app, and leaving it should land on the tracker rather
     * than outside the app — when there is a tracker to land on.
     */
    private fun leave() {
        if (isTaskRoot && store.load().effectiveMode(canRunHere) != null) {
            startActivity(Intent(this, MainActivity::class.java))
        }
        finish()
    }

    private fun chosen(): AppMode = if (modeGroup.checkedRadioButtonId == R.id.mode_phone) AppMode.ON_PHONE else AppMode.REMOTE

    /** Shows what goes with the mode picked, and where the record is in the mode saved. */
    private fun showForChoice() {
        addressLayout.visibility = if (chosen() == AppMode.REMOTE) View.VISIBLE else View.GONE
        val saved = store.load()
        val running = saved.effectiveMode(canRunHere)
        phoneSection.visibility = if (running == AppMode.ON_PHONE) View.VISIBLE else View.GONE
        dataLocation.text = when (running) {
            AppMode.ON_PHONE -> getString(R.string.data_on_phone, LocalServer.dataFile(this).absolutePath)
            AppMode.REMOTE -> getString(R.string.data_on_server, saved.remoteOrigin().getOrNull().toString())
            null -> ""
        }
    }

    private fun save() {
        val current = store.load()
        when (chosen()) {
            AppMode.ON_PHONE -> done(current.copy(mode = AppMode.ON_PHONE))
            AppMode.REMOTE -> ServerAddress.parse(address.text.toString()).fold(
                onSuccess = { check(it, current) },
                onFailure = { addressLayout.error = it.message },
            )
        }
    }

    /**
     * Asks [origin] whether it is an HHF server before saving it: an address
     * that is mistyped, or is some other site, is better found out here than
     * on a blank page.
     */
    private fun check(origin: Origin, current: AppConfig) {
        setChecking(getString(R.string.checking, origin.toString()))
        thread(name = "hhf-check-server") {
            val version = Health.probe(origin, connectTimeoutMs = 6_000, readTimeoutMs = 6_000)
            runOnUiThread {
                if (isFinishing || isDestroyed) return@runOnUiThread
                setChecking(null)
                if (version == null) {
                    addressLayout.error = getString(R.string.not_an_hhf_server, origin.toString())
                } else {
                    done(current.copy(mode = AppMode.REMOTE, serverAddress = origin.toString()))
                }
            }
        }
    }

    private fun setChecking(text: String?) {
        save.isEnabled = text == null
        checking.text = text.orEmpty()
        checking.visibility = if (text == null) View.GONE else View.VISIBLE
    }

    /** Saves, and goes (back) to the main screen, which applies the change. */
    private fun done(config: AppConfig) {
        store.save(config)
        startActivity(Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP))
        finish()
    }

    private fun describe(s: ServerState): String = when (s) {
        is ServerState.Running -> getString(R.string.status_running, s.version, s.origin.toString())
        is ServerState.Starting -> getString(R.string.status_starting)
        is ServerState.Restarting -> getString(R.string.status_restarting, s.exitCode)
        is ServerState.Failed -> getString(R.string.status_failed, s.exitCode)
        is ServerState.Stopped -> getString(R.string.status_stopped)
    }
}
