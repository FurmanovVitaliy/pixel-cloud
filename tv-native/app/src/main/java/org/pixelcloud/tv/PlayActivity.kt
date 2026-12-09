package org.pixelcloud.tv

import android.graphics.Color
import android.os.Bundle
import android.util.Log
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.SurfaceHolder
import android.view.SurfaceView
import android.view.View
import android.view.WindowManager
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import org.pixelcloud.tv.ui.TvActivity
import kotlin.concurrent.thread

class PlayActivity : TvActivity(), SurfaceHolder.Callback {
    override val homeCloses = false
    private var session: PlaySession? = null
    private lateinit var stats: TextView

    // The site's Overlay: what the session is doing, or how it ended, over the dark screen.
    private lateinit var state: FrameLayout
    private var started = false
    private lateinit var root: FrameLayout

    // The saves are locked on this TV (PlayPage.tsx — keys.status locked): the screen asks before the game starts.
    private var asking = false
    private var ticking = false

    // The surface is there; the game starts once the saves are open or the player chose to play without.
    private var surfaceReady = false

    // The session is over: the pad walks the end screen's buttons, not the game.
    private var over = false
    private lateinit var menu: LinearLayout
    private var pad: GamepadLoop? = null

    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        // Android brought the screen back: the game is not started again by itself — back to its page.
        if (b != null) {
            finish()
            return
        }
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        // Asks the TV for its game mode (ALLM): without it the TV's picture processing adds tens of ms.
        if (android.os.Build.VERSION.SDK_INT >= 30) {
            window.setPreferMinimalPostProcessing(true)
            window.insetsController?.let {
                it.hide(android.view.WindowInsets.Type.statusBars() or android.view.WindowInsets.Type.navigationBars())
                it.systemBarsBehavior = android.view.WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            }
        } else {
            @Suppress("DEPRECATION")
            window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_FULLSCREEN or
                View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
        }
        root = FrameLayout(this).apply { setBackgroundColor(Color.BLACK) }
        val sv = SurfaceView(this)
        sv.holder.addCallback(this)
        root.addView(sv, FrameLayout.LayoutParams(-1, -1))
        // The overlay of the site's Stats.tsx: label and value in two columns, over the game's corner.
        stats =
            TextView(this).apply {
                setTextColor(Color.rgb(0xf3, 0xf1, 0xec))
                textSize = 12f
                typeface = android.graphics.Typeface.MONOSPACE
                setPadding(24, 16, 24, 16)
                background =
                    android.graphics.drawable.GradientDrawable().apply {
                        setColor(0xB3000000.toInt())
                        cornerRadius = 24f
                    }
                visibility = if (prefs.getBoolean("stats", false)) View.VISIBLE else View.GONE
            }
        state = FrameLayout(this).apply { setBackgroundColor(0xE6161616.toInt()) }
        root.addView(stats, FrameLayout.LayoutParams(-2, -2, Gravity.TOP or Gravity.END).apply { setMargins(32, 32, 32, 32) })
        root.addView(state, FrameLayout.LayoutParams(-1, -1))
        // The site's stream controls (PlayPage.tsx, shown while Start is held): a dark rounded bar of the
        // site's buttons, the ember ring on the one in focus.
        val L = org.pixelcloud.tv.ui.SiteLook
        val quiet = org.pixelcloud.tv.ui.SiteLook.Variant.GHOST
        menu =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                background =
                    android.graphics.drawable.GradientDrawable().apply {
                        setColor(0xCC000000.toInt())
                        cornerRadius = L.px(context, 16f)
                    }
                val p = L.px(context, 12f).toInt()
                setPadding(p, p, p, p)
                visibility = View.GONE
                val h = L.buttonHeight(context, org.pixelcloud.tv.ui.SiteLook.Variant.PRIMARY)

                fun add(b: Button) =
                    addView(
                        b,
                        LinearLayout.LayoutParams(-2, h).apply {
                            leftMargin = L.px(context, 6f).toInt()
                            rightMargin = leftMargin
                        },
                    )
                add(L.button(this@PlayActivity, "Back to game").apply { setOnClickListener { showMenu(false) } })
                // The frame rate as the site's play bar has it (frameRate.ts): 30, 60, auto, kept for the next game.
                add(
                    L.button(this@PlayActivity, rateLabel(), quiet, R.drawable.ic_monitor).apply {
                        setOnClickListener {
                            val next = RATES[(RATES.indexOf(rate()) + 1) % RATES.size]
                            prefs.edit().putString("frameRate", next).apply()
                            session?.fps = fpsChoice(next)
                            text = rateLabel().uppercase()
                        }
                    },
                )
                // The resolution as the site's play bar has it (resolution.ts): auto or 1080p, from the next game.
                add(
                    L.button(this@PlayActivity, resolutionLabel(), quiet).apply {
                        setOnClickListener {
                            prefs.edit().putString("resolution", if (resolution() == "auto") "1080" else "auto").apply()
                            text = resolutionLabel().uppercase()
                        }
                    },
                )
                add(
                    L.button(this@PlayActivity, statsLabel(), quiet).apply {
                        setOnClickListener {
                            val on = stats.visibility != View.VISIBLE
                            stats.visibility = if (on) View.VISIBLE else View.GONE
                            prefs.edit().putBoolean("stats", on).apply()
                            session?.statsToStation = on
                            text = statsLabel().uppercase()
                        }
                    },
                )
                add(L.button(this@PlayActivity, "Leave", quiet, R.drawable.ic_chevron_left).apply { setOnClickListener { finish() } })
            }
        root.addView(menu, FrameLayout.LayoutParams(-2, -2, Gravity.CENTER))
        // The surface can start the game as soon as it exists. While the device key is still closed,
        // asking blocks that until reopenSaves decides.
        val savesLocked = org.pixelcloud.tv.keys.Keys.unlocked == null
        if (savesLocked) asking = true
        setContentView(root)
        pad =
            GamepadLoop(
                send = { session?.sendPad(it) ?: false },
                toMenu = { menuOpen },
                onHold = { runOnUiThread { showMenu(!menuOpen) } },
            )
        if (savesLocked) reopenSaves() else phase("Starting the game on the server")
    }

    // An update restores this screen with the key still closed. Open the stored seal first.
    // A seal that will not open logs out. Anything else is the password sheet, as before.
    private fun reopenSaves() {
        asking = true
        thread {
            val user = runCatching { Api.me() }.getOrNull()
            val keep = user == null || org.pixelcloud.tv.keys.Keys.atLaunch(user.email)
            runOnUiThread {
                if (isFinishing) return@runOnUiThread
                if (!keep) {
                    Session.logOut(this)
                    return@runOnUiThread
                }
                if (org.pixelcloud.tv.keys.Keys.unlocked == null) {
                    askSaves()
                } else {
                    asking = false
                    phase("Starting the game on the server")
                    begin()
                }
            }
        }
    }

    override fun surfaceCreated(h: SurfaceHolder) {
        VideoSurface.surface.set(h.surface)
        surfaceReady = true
        begin()
    }

    private fun begin() {
        if (started || asking || !surfaceReady) return
        started = true
        val game = intent.getStringExtra("game") ?: return finish()
        val codec = intent.getStringExtra("codec") ?: "AV1"
        // The panel's own pixels, not displayMetrics': Android TV draws its interface at 1080p on a 4K
        // panel too, and the station picks 1440p by the screen.

        @Suppress("DEPRECATION")
        val mode = windowManager.defaultDisplay.mode
        val (panelW, panelH) =
            org.pixelcloud.tv.lib.panelSize(
                mode.physicalWidth,
                mode.physicalHeight,
                listOf(systemProperty("sys.display-size"), systemProperty("vendor.display-size")),
            )
        val (width, height) = org.pixelcloud.tv.lib.screenToSend(panelW, panelH, resolution())
        thread {
            val (vendor, product) = PadMap.ids(PadMap.playerPad())
            val id = runCatching { Api.play(game, width, height, vendor, product) }
            runOnUiThread {
                id.onFailure { e ->
                    val err = e as? ApiError
                    if (err?.serviceCode == "API-018") {
                        busy(game)
                        return@runOnUiThread
                    }
                    ended(
                        EndReason.ERROR,
                        org.pixelcloud.tv.lib.playErrorText(err?.status ?: 0, err?.serviceCode ?: ""),
                        startFailed = true,
                    )
                }
                id.onSuccess { sid ->
                    Log.i(PlaySession.TAG, "session $sid")
                    session =
                        PlaySession(
                            this, sid, codec,
                            onState = { s -> runOnUiThread { phase(s) } },
                            onEnd = { reason, r -> runOnUiThread { ended(reason, r) } },
                            onPad = { pad?.resend() },
                            onWarning = { w -> runOnUiThread { warn(w) } },
                        ).also {
                            it.fps = fpsChoice(rate())
                            it.statsToStation = stats.visibility == View.VISIBLE
                            it.start()
                        }
                }
            }
        }
        // begin runs again after the player ends their other game (askBusy): one tick loop.
        if (!ticking) {
            ticking = true
            stats.postDelayed(::tick, 1000)
        }
    }

    // The host PC did not pass the owner's check: the game goes on, a strip at the top tells the
    // player — for TRUST_WARNING_MS, and again whenever the menu is open. PlaySession words its warnings
    // itself; the check's reason is the part in brackets.
    private var warning: View? = null

    private fun warn(w: String) {
        val L = org.pixelcloud.tv.ui.SiteLook
        val reason = Regex("\\((.*)\\)").find(w)?.groupValues?.get(1)
        val text =
            android.text.SpannableStringBuilder().apply {
                if (reason != null) {
                    append("This server could not be verified", android.text.style.StyleSpan(android.graphics.Typeface.BOLD), 0)
                    append(
                        " — $reason. Your saved games stay off it: this game starts afresh. Do not enter passwords in it.",
                        android.text.style.ForegroundColorSpan(L.muted),
                        0,
                    )
                } else {
                    append(w)
                }
            }
        val strip =
            L.body(this, "", 14f).apply {
                this.text = text
                setCompoundDrawablesRelative(
                    getDrawable(R.drawable.ic_circle_alert)!!.mutate().apply {
                        val sz = L.px(this@PlayActivity, 16f).toInt()
                        setBounds(0, 0, sz, sz)
                        setTint(L.ember)
                    },
                    null,
                    null,
                    null,
                )
                compoundDrawablePadding = L.px(this@PlayActivity, 10f).toInt()
                val v = L.px(this@PlayActivity, 10f).toInt()
                val h = L.px(this@PlayActivity, 16f).toInt()
                setPadding(h, v, h, v)
                background =
                    android.graphics.drawable.GradientDrawable().apply {
                        setColor(0xCC000000.toInt())
                        cornerRadius = L.px(this@PlayActivity, 16f)
                    }
            }
        warning?.let { (it.parent as? android.view.ViewGroup)?.removeView(it) }
        warning = strip
        (window.decorView.findViewById<android.view.ViewGroup>(android.R.id.content).getChildAt(0) as FrameLayout)
            .addView(
                strip,
                FrameLayout.LayoutParams(L.px(this, 560f).toInt(), -2, Gravity.TOP or Gravity.CENTER_HORIZONTAL).apply {
                    topMargin = L.px(this@PlayActivity, 64f).toInt()
                },
            )
        strip.postDelayed({ if (!menuOpen) strip.visibility = View.GONE }, TRUST_WARNING_MS)
    }

    // askSaves is OpenSaves (PlayerKeys.tsx) on the TV: the password opens the saves here; Play without saves
    // starts the game with a fresh profile, as before; Back leaves.
    private fun askSaves() {
        asking = true
        state.removeAllViews()
        state.visibility = View.VISIBLE
        val L = org.pixelcloud.tv.ui.SiteLook
        val sheet = org.pixelcloud.tv.ui.KeyboardSheet(this, root)
        keyboard = sheet
        val password = org.pixelcloud.tv.ui.TextField(this, "Your password", secret = true)
        password.onOpen = sheet::open
        val error = L.alert(this, "").apply { visibility = View.GONE }
        val open = L.button(this, "Open saves")
        password.onSubmit = { open.performClick() }
        open.setOnClickListener {
            if (password.value.isEmpty()) return@setOnClickListener
            open.isEnabled = false
            open.text = "OPENING…"
            error.visibility = View.GONE
            val pw = password.value
            thread {
                val r =
                    runCatching {
                        org.pixelcloud.tv.keys.Keys.atLogin(
                            org.pixelcloud.tv.keys.Keys.account,
                            pw,
                            Api.loginSession ?: "",
                        )
                        org.pixelcloud.tv.keys.Keys.unlocked != null
                    }
                runOnUiThread {
                    if (r.getOrNull() == true) {
                        go()
                        return@runOnUiThread
                    }
                    open.isEnabled = true
                    open.text = "OPEN SAVES"
                    error.text = r.exceptionOrNull()?.message ?: "The password did not open your saves."
                    error.visibility = View.VISIBLE
                }
            }
        }
        val without =
            L.button(this, "Play without saves", org.pixelcloud.tv.ui.SiteLook.Variant.OUTLINE).apply {
                setOnClickListener { go() }
            }
        val back =
            L.button(this, "Back", org.pixelcloud.tv.ui.SiteLook.Variant.GHOST).apply {
                setOnClickListener { finish() }
            }
        val h = L.buttonHeight(this, org.pixelcloud.tv.ui.SiteLook.Variant.PRIMARY)
        val gap = { v: Float -> L.px(this, v).toInt() }
        val col =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                addView(L.h2(context, "Your saves are locked"))
                addView(
                    L.body(context, "This TV keeps no key to them yet. Enter your password to open them here.", 14f, L.muted),
                    LinearLayout.LayoutParams(-1, -2).apply { topMargin = gap(4f) },
                )
                addView(password, LinearLayout.LayoutParams(-1, -2).apply { topMargin = gap(16f) })
                addView(open, LinearLayout.LayoutParams(-1, h).apply { topMargin = gap(12f) })
                addView(error, LinearLayout.LayoutParams(-1, -2).apply { topMargin = gap(12f) })
                addView(View(context).apply { setBackgroundColor(L.line) }, LinearLayout.LayoutParams(-1, 1).apply { topMargin = gap(24f) })
                for (l in listOf(
                    "Games start with a fresh profile. Progress in games without Steam Cloud is gone when the session ends.",
                    "Steam Cloud keeps saving as usual; Steam asks you to sign in by QR each time.",
                    "Your saves on PixelCloud stay as they are: the recovery file opens them whenever you find it.",
                )) addView(L.body(context, "· $l", 13f, L.muted), LinearLayout.LayoutParams(-1, -2).apply { topMargin = gap(6f) })
                addView(without, LinearLayout.LayoutParams(-1, h).apply { topMargin = gap(16f) })
                addView(
                    back,
                    LinearLayout.LayoutParams(-2, h).apply {
                        topMargin = gap(12f)
                        gravity = Gravity.CENTER_HORIZONTAL
                    },
                )
            }
        state.addView(col, FrameLayout.LayoutParams(L.px(this, 560f).toInt(), -2, Gravity.CENTER))
        password.box.requestFocus()
    }

    // busy: the player is still in another game. They end it and this one starts, or go
    // back to it — usePlaySession.ts — bindOrEnd and PlayPage.tsx's question.
    private fun busy(game: String) {
        thread {
            val current = runCatching { Api.currentPlay() }.getOrNull()
            val name = current?.let { c -> runCatching { Api.game(c.gameId).game.name }.getOrDefault("") } ?: ""
            runOnUiThread {
                // It ended meanwhile.
                if (current == null) {
                    started = false
                    begin()
                    return@runOnUiThread
                }
                askBusy(current.gameId, name)
            }
        }
    }

    private fun askBusy(
        other: String,
        name: String,
    ) {
        asking = true
        state.removeAllViews()
        state.visibility = View.VISIBLE
        val L = org.pixelcloud.tv.ui.SiteLook
        val end = L.button(this, "End it and play")
        val back =
            L.button(
                this,
                if (name.isEmpty()) "Back to it" else "Back to $name",
                org.pixelcloud.tv.ui.SiteLook.Variant.GHOST,
            )
        end.setOnClickListener {
            end.isEnabled = false
            phase("Ending the other game")
            thread {
                val r = runCatching { Api.endPlay(other) }
                runOnUiThread {
                    r.onFailure { e ->
                        val err = e as? ApiError
                        ended(
                            EndReason.ERROR,
                            org.pixelcloud.tv.lib.playErrorText(err?.status ?: 0, err?.serviceCode ?: ""),
                            startFailed = true,
                        )
                    }
                    r.onSuccess {
                        asking = false
                        started = false
                        phase("Starting the game on the server")
                        begin()
                    }
                }
            }
        }
        back.setOnClickListener {
            finish()
            startActivity(android.content.Intent(this, PlayActivity::class.java).putExtra("game", other))
        }
        val h = L.buttonHeight(this, org.pixelcloud.tv.ui.SiteLook.Variant.PRIMARY)
        val col =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER_HORIZONTAL
                addView(
                    L.body(
                        context,
                        if (name.isEmpty()) "You are still in another game" else "You are still playing $name",
                        24f,
                        L.ink,
                        700,
                    ).apply {
                        gravity = Gravity.CENTER
                    },
                )
                addView(
                    L.body(
                        context,
                        "One game runs at a time. End it to start this one: its progress is saved first. A game left without ending waits 5 minutes for you.",
                        15f,
                        L.muted,
                    ).apply {
                        gravity = Gravity.CENTER
                        setLineSpacing(0f, 1.6f)
                    },
                    LinearLayout.LayoutParams(L.px(context, 560f).toInt(), -2).apply { topMargin = L.px(context, 12f).toInt() },
                )
                addView(
                    LinearLayout(context).apply {
                        orientation = LinearLayout.HORIZONTAL
                        gravity = Gravity.CENTER
                        addView(end, LinearLayout.LayoutParams(-2, h).apply { rightMargin = L.px(context, 12f).toInt() })
                        addView(back, LinearLayout.LayoutParams(-2, h))
                    },
                    LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.px(context, 32f).toInt() },
                )
            }
        state.addView(col, FrameLayout.LayoutParams(-2, -2, Gravity.CENTER))
        end.requestFocus()
    }

    // go leaves the saves' screen and starts the game.
    private fun go() {
        keyboard?.close()
        keyboard = null
        asking = false
        phase("Starting the game on the server")
        begin()
    }

    // phase: the spinner, what the session does and the gamepad's line; empty — the game is on, nothing over it.
    private fun phase(title: String) {
        state.removeAllViews()
        if (title.isEmpty()) {
            state.visibility = View.GONE
            return
        }
        state.visibility = View.VISIBLE
        val L = org.pixelcloud.tv.ui.SiteLook
        val col =
            org.pixelcloud.tv.ui.StateScreen.loading(this, "").apply {
                removeViewAt(childCount - 1)
                addView(
                    L.body(context, title, 24f, L.ink, 700).apply {
                        gravity = Gravity.CENTER
                    },
                    LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.px(context, 28f).toInt() },
                )
                val text =
                    if (title.startsWith(
                            "Connection lost",
                        )
                    ) {
                        "The game is paused and waits for you for 5 minutes."
                    } else {
                        "This takes a few seconds."
                    }
                addView(
                    L.body(context, text, 15f, L.muted),
                    LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.px(context, 12f).toInt() },
                )
                addView(
                    org.pixelcloud.tv.ui.GamepadStatus(context),
                    LinearLayout.LayoutParams(-2, -2).apply {
                        topMargin = L.px(context, 32f).toInt()
                    },
                )
            }
        state.addView(col, FrameLayout.LayoutParams(-2, -2, Gravity.CENTER))
    }

    // ended: PlayPage.tsx's ENDED — the title and text of the reason (an error says its own message), Log in
    // or Start again, and Library. The focus goes on Library, so A held from the game does not start it anew.
    // startFailed: POST /play was refused — the site's words for it (playErrorText) and only Back.
    private fun ended(
        reason: EndReason,
        message: String,
        startFailed: Boolean = false,
    ) {
        over = true
        state.removeAllViews()
        state.visibility = View.VISIBLE
        showMenu(false)
        val L = org.pixelcloud.tv.ui.SiteLook
        val (title, text) =
            when (reason) {
                EndReason.RESTART -> "The session has ended" to "The game was closed, the server dropped it, or you were away longer than 5 minutes."
                EndReason.LOGIN -> "Your login has expired" to "Log in again to come back to the game."
                EndReason.BLOCKED -> "This account is blocked" to "Ask the owner of PixelCloud."
                EndReason.ERROR -> "Something went wrong" to message
            }
        val game = intent.getStringExtra("game")
        val library =
            L.button(
                this,
                if (startFailed) "Back" else "Library",
                org.pixelcloud.tv.ui.SiteLook.Variant.GHOST,
            ).apply {
                // Back after a refused start goes to the game page; Library after a game goes past it, to the library.
                setOnClickListener {
                    if (!startFailed) {
                        startActivity(
                            android.content.Intent(this@PlayActivity, LibraryActivity::class.java)
                                .addFlags(
                                    android.content.Intent.FLAG_ACTIVITY_CLEAR_TOP or android.content.Intent.FLAG_ACTIVITY_SINGLE_TOP,
                                ),
                        )
                    }
                    finish()
                }
            }
        val first =
            if (startFailed) {
                null
            } else {
                when (reason) {
                    EndReason.LOGIN -> L.button(this, "Log in").apply { setOnClickListener { Session.logOut(this@PlayActivity) } }
                    EndReason.BLOCKED -> null
                    else ->
                        L.button(this, "Start again").apply {
                            setOnClickListener {
                                finish()
                                startActivity(android.content.Intent(this@PlayActivity, PlayActivity::class.java).putExtra("game", game))
                            }
                        }
                }
            }
        val h = L.buttonHeight(this, org.pixelcloud.tv.ui.SiteLook.Variant.PRIMARY)
        val col =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER_HORIZONTAL
                addView(L.body(context, title, 28f, L.ink, 700).apply { gravity = Gravity.CENTER })
                addView(
                    L.body(context, text, 15f, L.muted).apply {
                        gravity = Gravity.CENTER
                        setLineSpacing(0f, 1.6f)
                    },
                    LinearLayout.LayoutParams(L.px(context, 560f).toInt(), -2).apply { topMargin = L.px(context, 12f).toInt() },
                )
                addView(
                    LinearLayout(context).apply {
                        orientation = LinearLayout.HORIZONTAL
                        gravity = Gravity.CENTER
                        if (first != null) {
                            addView(
                                first,
                                LinearLayout.LayoutParams(-2, h).apply { rightMargin = L.px(context, 12f).toInt() },
                            )
                        }
                        addView(library, LinearLayout.LayoutParams(-2, h))
                    },
                    LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.px(context, 32f).toInt() },
                )
            }
        state.addView(col, FrameLayout.LayoutParams(-2, -2, Gravity.CENTER))
        library.requestFocus()
    }

    private val TRUST_WARNING_MS = 10_000L
    private val prefs by lazy { getSharedPreferences("play", MODE_PRIVATE) }
    private val RATES = listOf("30", "60", "auto")

    // Unchosen: auto, as on the PC — the native player is not held to 30.
    private fun rate() = prefs.getString("frameRate", "auto")!!.takeIf { it in RATES } ?: "auto"

    // The site's play bar: "Auto fps" / "30 fps", "Show stats" / "Hide stats".
    private fun rateLabel() = if (rate() == "auto") "Auto fps" else "${rate()} fps"

    private fun resolution() = if (prefs.getString("resolution", "auto") == "1080") "1080" else "auto"

    private fun resolutionLabel() = if (resolution() == "auto") "Auto res" else "1080p"

    private fun statsLabel() = if (stats.visibility == View.VISIBLE) "Hide stats" else "Show stats"

    private fun fpsChoice(r: String) =
        when (r) {
            "30" -> "low"
            "60" -> "full"
            else -> null
        }

    private fun tick() {
        if (isFinishing) return
        val line = VideoSurface.stats.line()
        Log.i(SurfaceDecoder.TAG, line.replace('\n', ' '))
        if (stats.visibility == View.VISIBLE) stats.text = overlayText()
        stats.postDelayed(::tick, 1000)
    }

    // overlayText is Stats.tsx's lines; Delay and Display as the site counts them, Display from the decoder here.
    private fun overlayText(): String {
        val st = session?.status
        val shown = VideoSurface.stats.last

        fun ms(
            v: Double?,
            d: Int = 0,
        ) = v?.let { "%.${d}f ms".format(it) } ?: "—"

        fun mbit(k: Int) = "%.1f Mbit/s".format(k / 1000.0)
        val lines = ArrayList<Pair<String, String>>()
        if (st != null) {
            val s = st.sample
            lines += "Video" to "${st.width ?: 0}×${st.height ?: 0} · ${shown?.shown ?: st.fps} fps"
            lines += "Codec" to VideoSurface.stats.codec.ifEmpty { "—" }
            lines += "Bitrate" to mbit(s.kbps)
            st.target?.let { lines += "Target" to if (it >= org.pixelcloud.tv.rate.BITRATE.most) "max" else mbit(it) }
            lines += "Lost" to "${st.lost} packets"
            lines += "Jitter buffer" to ms(s.jitterMs)
            lines += "Dropped" to "${st.dropped} frames"
            lines += "Key frames" to "${st.keyFrames} · ${st.keyFramesAsked} asked"
            s.rttMs?.let { lines += "RTT" to ms(it) }
            lines += "Buffer" to "${st.pinnedMs} ms"
            val delay = shown?.meanMs?.let { org.pixelcloud.tv.rate.STATION_MS + (s.rttMs ?: 0.0) / 2 + (s.jitterMs ?: 0.0) + it }
            lines += "Delay" to ms(delay)
            shown?.meanMs?.let { lines += "Display" to "${ms(it)} · max ${shown.mostMs ?: 0} ms" }
            st.queueMs?.let { lines += "Queue" to ms(it, 1) }
            st.path?.let {
                lines += "Path" to
                    when (it) {
                        org.pixelcloud.tv.rate.ConnectionPath.RELAY -> "via server"
                        org.pixelcloud.tv.rate.ConnectionPath.LAN -> "local network"
                        else -> "direct"
                    }
            }
        }
        val pad = PadMap.playerPad()
        lines += "Pad" to (pad?.name ?: "—")
        val w = lines.maxOf { it.first.length }
        return lines.joinToString("\n") { (k, v) -> k.padEnd(w + 2) + v }
    }

    override fun surfaceChanged(
        h: SurfaceHolder,
        f: Int,
        w: Int,
        hh: Int,
    ) {}

    // Null only this screen's surface: a restart ("Start again") brings up the next screen's surface before
    // this one is torn down, and wiping the shared one would drop the decoder's output and loop the reconnect.
    override fun surfaceDestroyed(h: SurfaceHolder) {
        if (VideoSurface.surface.get() === h.surface) VideoSurface.surface.set(null)
    }

    // The menu takes the pad from the game: Start held, or Back on the remote.
    private fun showMenu(show: Boolean) {
        menu.visibility = if (show) View.VISIBLE else View.GONE
        warning?.visibility = if (show) View.VISIBLE else View.GONE
        if (show) menu.getChildAt(0).requestFocus()
    }

    private val menuOpen get() = menu.visibility == View.VISIBLE

    override fun dispatchKeyEvent(e: KeyEvent): Boolean {
        if (asking) {
            if (keyboard?.isOpen == true) return super.dispatchKeyEvent(e)
            when (e.keyCode) {
                KeyEvent.KEYCODE_BACK, KeyEvent.KEYCODE_BUTTON_B -> {
                    if (e.action == KeyEvent.ACTION_UP) finish()
                    return true
                }
                KeyEvent.KEYCODE_BUTTON_A -> {
                    if (e.action == KeyEvent.ACTION_UP) currentFocus?.performClick()
                    return true
                }
            }
            return super.dispatchKeyEvent(e)
        }
        if (over) {
            when (e.keyCode) {
                KeyEvent.KEYCODE_BACK, KeyEvent.KEYCODE_BUTTON_B -> {
                    if (e.action == KeyEvent.ACTION_UP) finish()
                    return true
                }
                KeyEvent.KEYCODE_BUTTON_A -> {
                    if (e.action == KeyEvent.ACTION_UP) currentFocus?.performClick()
                    return true
                }
            }
            return super.dispatchKeyEvent(e)
        }
        if (e.keyCode == KeyEvent.KEYCODE_BACK && !PadMap.isPad(e.device)) {
            if (e.action == KeyEvent.ACTION_UP) showMenu(!menuOpen)
            return true
        }
        if (menuOpen) {
            // B closes the menu, as Back does; the rest moves through it.
            if (e.keyCode == KeyEvent.KEYCODE_BUTTON_B) {
                if (e.action == KeyEvent.ACTION_UP) showMenu(false)
                return true
            }
            if (e.keyCode == KeyEvent.KEYCODE_BUTTON_A) {
                if (e.action == KeyEvent.ACTION_UP) currentFocus?.performClick()
                return true
            }
            pad?.onKey(e)
            return super.dispatchKeyEvent(e)
        }
        if (pad?.onKey(e) == true) return true
        return super.dispatchKeyEvent(e)
    }

    override fun dispatchGenericMotionEvent(e: MotionEvent): Boolean {
        if (!over && !asking && pad?.onMotion(e) == true && !menuOpen) return true
        return super.dispatchGenericMotionEvent(e)
    }

    override fun onDestroy() {
        pad?.stop()
        pad = null
        session?.leave()
        session = null
        super.onDestroy()
    }

    // A system property by android.os.SystemProperties, hidden from apps' API: "" when it is not there.
    private fun systemProperty(name: String): String =
        runCatching {
            Class.forName("android.os.SystemProperties").getMethod("get", String::class.java).invoke(null, name) as? String
        }.getOrNull() ?: ""
}
