package org.pixelcloud.tv

import android.content.Intent
import android.graphics.Bitmap
import android.os.Bundle
import android.util.Log
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import com.google.zxing.qrcode.decoder.ErrorCorrectionLevel
import org.pixelcloud.tv.keys.Crypto
import org.pixelcloud.tv.keys.Keys
import org.pixelcloud.tv.lib.SITE_HOST
import org.pixelcloud.tv.ui.KeyboardSheet
import org.pixelcloud.tv.ui.SiteLook
import org.pixelcloud.tv.ui.Spinner
import org.pixelcloud.tv.ui.TextField
import org.pixelcloud.tv.ui.TvActivity
import kotlin.concurrent.thread

// The phone confirms the sign-in: the QR is a link to the site, the password stays there.

class LoginActivity : TvActivity() {
    private val L = SiteLook

    // ticket drops a poll when the screen leaves it: another code, the email form, or onDestroy.
    @Volatile private var ticket = 0
    private var qrFailed = false

    private lateinit var qrPanel: LinearLayout
    private lateinit var emailPanel: LinearLayout
    private lateinit var qrImage: ImageView
    private lateinit var qrSpin: Spinner
    private lateinit var checking: LinearLayout
    private lateinit var emailSpin: Spinner
    private lateinit var codeView: TextView
    private lateinit var qrStatus: TextView
    private lateinit var qrAction: Button
    private lateinit var emailLink: TextView
    private lateinit var email: TextField
    private lateinit var password: TextField
    private lateinit var go: Button
    private lateinit var emailStatus: TextView

    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        val root = FrameLayout(this).apply { setBackgroundColor(L.ground) }
        qrPanel = qrColumn()
        emailPanel = emailColumn()
        checking = checkingColumn()
        // The form stays hidden while the open session is checked (RequireLogin's spinner).
        qrPanel.visibility = View.GONE
        emailPanel.visibility = View.GONE
        val width = L.dp(this, 420f).toInt()
        root.addView(qrPanel, FrameLayout.LayoutParams(width, -2, Gravity.CENTER))
        root.addView(emailPanel, FrameLayout.LayoutParams(width, -2, Gravity.CENTER))
        root.addView(checking, FrameLayout.LayoutParams(-2, -2, Gravity.CENTER))
        setContentView(root)
        val sheet = KeyboardSheet(this, root)
        keyboard = sheet
        for (f in listOf(email, password)) {
            f.onOpen = sheet::open
            f.onSubmit = { go.performClick() }
        }
        // Debug builds only: the address and password from the launch (adb am start --es email … --es password …),
        // for checks on the TV without its remote.
        if (BuildConfig.DEBUG) {
            intent.getStringExtra("email")?.let { email.value = it }
            intent.getStringExtra("password")?.let { password.value = it }
        }
        qrAction.setOnClickListener { if (qrFailed) showQr() else showEmail() }
        emailLink.setOnClickListener { showEmail() }
        go.setOnClickListener { passwordLogin() }
        // A session that is already open goes to the library. The code starts only after that,
        // so a returning player does not mint a sign-in for someone else to confirm.
        thread {
            val me = Api.me()
            // A seal that will not open logs out. No seal, or the hub not answering, stays on this login.
            val keep = me == null || Keys.atLaunch(me.email)
            runOnUiThread {
                if (isFinishing) return@runOnUiThread
                if (!keep) {
                    Session.logOut(this)
                    return@runOnUiThread
                }
                checking.visibility = View.GONE
                val stay = BuildConfig.DEBUG && intent.getBooleanExtra("stay", false)
                if (me != null && !stay) {
                    openLibrary()
                } else if (BuildConfig.DEBUG && intent.hasExtra("password")) {
                    showEmail()
                    go.performClick()
                } else if (emailPanel.visibility != View.VISIBLE) {
                    showQr()
                }
            }
        }
    }

    override fun onDestroy() {
        ticket++
        super.onDestroy()
    }

    // Back from the email form returns to the code. The keyboard takes Back first, while it is open.
    override fun onKeyDown(
        keyCode: Int,
        event: KeyEvent,
    ): Boolean {
        if (emailPanel.visibility == View.VISIBLE &&
            (keyCode == KeyEvent.KEYCODE_BACK || keyCode == KeyEvent.KEYCODE_BUTTON_B)
        ) {
            showQr()
            return true
        }
        return super.onKeyDown(keyCode, event)
    }

    private fun qrColumn(): LinearLayout {
        qrImage =
            ImageView(this).apply {
                scaleType = ImageView.ScaleType.FIT_CENTER
                // The picture is its own light card with rounded corners.
                // Empty until the code's picture is ready: a white box alone reads as a broken code.
                visibility = View.GONE
            }
        qrSpin = Spinner(this)
        codeView =
            TextView(this).apply {
                setTextColor(L.ink)
                textSize = 28f
                typeface = L.font(context, 700)
                letterSpacing = 0.18f
                gravity = Gravity.CENTER
            }
        val note =
            L.note(this).apply {
                text = "On your phone, open the camera and go to $SITE_HOST/tv"
                gravity = Gravity.CENTER
            }
        qrStatus =
            L.note(this).apply {
                gravity = Gravity.CENTER
                text = "Waiting for the phone…"
            }
        qrAction = L.primary(this, "Sign in with email")
        emailLink =
            L.note(this).apply {
                text = "Sign in with email"
                gravity = Gravity.CENTER
                isFocusable = true
                visibility = View.GONE
                setOnFocusChangeListener { _, focused -> setTextColor(if (focused) L.ink else L.muted) }
            }
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL

            fun gap(
                v: View,
                top: Float,
                h: Int = -2,
            ) = addView(
                v,
                LinearLayout.LayoutParams(-1, h).apply { topMargin = L.dp(context, top).toInt() },
            )
            addView(L.logo(context))
            gap(L.h1(context, "Sign in").apply { gravity = Gravity.CENTER }, 16f)
            val qr = L.dp(context, 176f).toInt()
            val box = FrameLayout(context)
            box.addView(qrImage, FrameLayout.LayoutParams(qr, qr, Gravity.CENTER))
            val spin = L.dp(context, 28f).toInt()
            box.addView(qrSpin, FrameLayout.LayoutParams(spin, spin, Gravity.CENTER))
            gap(box, 12f, qr)
            (box.layoutParams as LinearLayout.LayoutParams).width = qr
            (box.layoutParams as LinearLayout.LayoutParams).gravity = Gravity.CENTER_HORIZONTAL
            gap(codeView, 10f)
            gap(note, 6f)
            gap(qrStatus, 8f)
            gap(qrAction, 14f, L.dp(context, 48f).toInt())
            gap(emailLink, 10f)
        }
    }

    private fun emailColumn(): LinearLayout {
        email = TextField(this, "Email", secret = false)
        password = TextField(this, "Password", secret = true)
        go = L.primary(this, "Log in")
        emailStatus = L.note(this)
        emailSpin = Spinner(this).apply { visibility = View.GONE }
        val useCode =
            L.note(this).apply {
                text = "Use the code"
                gravity = Gravity.CENTER
                isFocusable = true
                setTextColor(L.faint)
                setOnClickListener { showQr() }
                setOnFocusChangeListener { _, focused -> setTextColor(if (focused) L.ink else L.faint) }
            }
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL

            fun gap(
                v: View,
                top: Float,
                h: Int = -2,
            ) = addView(
                v,
                LinearLayout.LayoutParams(-1, h).apply { topMargin = L.dp(context, top).toInt() },
            )
            addView(L.logo(context))
            gap(L.h1(context, "Log in"), 24f)
            gap(email, 16f)
            gap(password, 12f)
            gap(go, 16f, L.dp(context, 48f).toInt())
            val status =
                LinearLayout(context).apply {
                    gravity = Gravity.CENTER
                    val s = L.dp(context, 18f).toInt()
                    addView(emailSpin, LinearLayout.LayoutParams(s, s))
                    addView(emailStatus, LinearLayout.LayoutParams(-2, -2).apply { leftMargin = L.dp(context, 8f).toInt() })
                }
            gap(status, 12f)
            gap(useCode, 16f)
            gap(L.note(context, L.faint).apply { text = "No account or forgot the password? Go to $SITE_HOST." }, 12f)
        }
    }

    // showQr mints a new key and a new code. restarts counts a code the server no longer has.
    private fun showQr(restarts: Int = 0) {
        ticket++
        val mine = ticket
        qrFailed = false
        emailPanel.visibility = View.GONE
        qrPanel.visibility = View.VISIBLE
        qrImage.setImageDrawable(null)
        qrImage.visibility = View.GONE
        qrSpin.visibility = View.VISIBLE
        codeView.text = ""
        qrStatus.setTextColor(L.muted)
        qrStatus.text = "Waiting for the phone…"
        qrAction.text = "SIGN IN WITH EMAIL"
        emailLink.visibility = View.GONE
        qrAction.requestFocus()
        thread {
            val failed =
                runCatching {
                    val pair = Crypto.newKeyPair()
                    val started = Api.startTvLogin(Crypto.b64(pair.public))
                    if (mine != ticket) return@runCatching
                    val picture = qrBitmap(BuildConfig.SITE + "/tv?code=" + started.userCode)
                    val label = shownCode(started.userCode)
                    runOnUiThread {
                        if (mine != ticket || isFinishing) return@runOnUiThread
                        qrImage.setImageBitmap(picture)
                        qrImage.visibility = View.VISIBLE
                        qrSpin.visibility = View.GONE
                        codeView.text = label
                    }
                    if (mine != ticket) return@runCatching
                    waitForPhone(mine, started.deviceCode, pair, restarts)
                }.exceptionOrNull()
            if (failed != null && mine == ticket) {
                Log.w("PCTV", "tv login code", failed)
                runOnUiThread {
                    if (mine != ticket || isFinishing) return@runOnUiThread
                    giveUp("Could not reach PixelCloud. Check the connection and try again.")
                }
            }
        }
    }

    private fun waitForPhone(
        mine: Int,
        deviceCode: String,
        pair: Crypto.KeyPair,
        restarts: Int,
    ) {
        while (mine == ticket && !isFinishing) {
            try {
                val answer = Api.pollTvLogin(deviceCode)
                if (mine != ticket) return
                if (answer.status == "approved") {
                    Api.loginSession = answer.sessionId
                    runOnUiThread { if (mine == ticket && !isFinishing) approvedLook() }
                    // The phone wrapped the saves for this key. A failure leaves the session,
                    // and the game then starts without saves, as a password login does.
                    runCatching { Keys.acceptRemote(answer.email, answer.deviceId, pair.private) }
                        .onFailure { Log.w("PCKEYS", "keys from phone", it) }
                    runOnUiThread { if (mine == ticket && !isFinishing) openLibrary() }
                    return
                }
                runOnUiThread {
                    if (mine != ticket || isFinishing || qrFailed) return@runOnUiThread
                    if (qrStatus.currentTextColor == L.danger) {
                        qrStatus.setTextColor(L.muted)
                        qrStatus.text = "Waiting for the phone…"
                    }
                }
            } catch (e: ApiError) {
                if (mine != ticket) return
                if (e.status == 404) {
                    if (restarts < 2) {
                        runOnUiThread { if (mine == ticket && !isFinishing) showQr(restarts + 1) }
                    } else {
                        runOnUiThread {
                            if (mine != ticket || isFinishing) return@runOnUiThread
                            giveUp("This code is unknown or has expired.")
                        }
                    }
                    return
                }
                Log.w("PCTV", "tv login poll", e)
                showUnreachable(mine)
            } catch (e: Exception) {
                if (mine != ticket) return
                Log.w("PCTV", "tv login poll", e)
                showUnreachable(mine)
            }
            try {
                Thread.sleep(POLL_MS)
            } catch (_: InterruptedException) {
                return
            }
        }
    }

    // The phone said yes: the code blurs and dims, the spinner turns over it until the library opens.
    private fun approvedLook() {
        val sharp = (qrImage.drawable as? android.graphics.drawable.BitmapDrawable)?.bitmap ?: return
        val soft = android.graphics.drawable.BitmapDrawable(resources, blurred(sharp)).apply { isFilterBitmap = true }
        val fade = android.graphics.drawable.TransitionDrawable(arrayOf(qrImage.drawable, soft)).apply { isCrossFadeEnabled = true }
        qrImage.setImageDrawable(fade)
        fade.startTransition(400)
        qrSpin.visibility = View.VISIBLE
        qrSpin.bringToFront()
        qrStatus.setTextColor(L.muted)
        qrStatus.text = "Opening your saves…"
    }

    // A cheap blur for Android 11, which has no RenderEffect: down to a few pixels in steps, then drawn up
    // with filtering; dimmed so the spinner reads on it.
    private fun blurred(src: Bitmap): Bitmap {
        var b = src
        for (side in intArrayOf(128, 48, 20)) b = Bitmap.createScaledBitmap(b, side, side, true)
        val out = Bitmap.createScaledBitmap(b, 160, 160, true).copy(Bitmap.Config.ARGB_8888, true)
        android.graphics.Canvas(out).drawColor((L.ground and 0x00FFFFFF) or 0x99000000.toInt())
        return out
    }

    private fun showUnreachable(mine: Int) {
        runOnUiThread {
            if (mine != ticket || isFinishing || qrFailed) return@runOnUiThread
            qrStatus.setTextColor(L.danger)
            qrStatus.text = "Could not reach PixelCloud. Check the connection and try again."
        }
    }

    // giveUp stops this code. Try again mints another; the email link is the other way in.
    private fun giveUp(message: String) {
        qrFailed = true
        qrImage.visibility = View.GONE
        qrSpin.visibility = View.GONE
        qrStatus.setTextColor(L.danger)
        qrStatus.text = message
        qrAction.text = "TRY AGAIN"
        emailLink.visibility = View.VISIBLE
        qrAction.requestFocus()
    }

    private fun showEmail() {
        ticket++
        qrPanel.visibility = View.GONE
        emailPanel.visibility = View.VISIBLE
        go.isEnabled = true
        go.text = "LOG IN"
        emailStatus.text = ""
        email.box.requestFocus()
    }

    private fun passwordLogin() {
        if (email.value.isBlank() || password.value.isEmpty()) {
            emailStatus.setTextColor(L.danger)
            emailStatus.text = if (email.value.isBlank()) "Enter your email." else "Enter your password."
            return
        }
        go.isEnabled = false
        go.text = "LOGGING IN…"
        emailStatus.text = ""
        emailSpin.visibility = View.VISIBLE
        val e = email.value.trim()
        val p = password.value
        val mine = ticket
        thread {
            val err =
                runCatching {
                    val start = android.os.SystemClock.elapsedRealtime()
                    val session = Api.passwordLogin(e, p)
                    Api.loginSession = session
                    val loggedIn = android.os.SystemClock.elapsedRealtime()
                    runOnUiThread { if (mine == ticket) go.text = "OPENING YOUR SAVES…" }
                    // A failure here leaves the keys for the next login: the game then starts without saves.
                    runCatching { Keys.atLogin(e, p, session) }.onFailure { Log.w("PCKEYS", "keys at login", it) }
                    // Where a login's time goes: the login itself, then opening the saves.
                    Log.i("PCKEYS", "login ${loggedIn - start} ms, saves ${android.os.SystemClock.elapsedRealtime() - loggedIn} ms")
                }.exceptionOrNull()
            runOnUiThread {
                if (mine != ticket || isFinishing) return@runOnUiThread
                if (err == null) {
                    openLibrary()
                } else {
                    // LoginPage.tsx — loginErrorText.
                    emailStatus.setTextColor(L.danger)
                    emailStatus.text =
                        when ((err as? ApiError)?.status) {
                            401, 404 -> "The email or password is wrong."
                            403 -> "This account is blocked. Ask the owner of PixelCloud."
                            400 -> "Check the email and the password."
                            else -> "Could not reach PixelCloud. Check the connection and try again."
                        }
                    go.isEnabled = true
                    go.text = "LOG IN"
                    emailSpin.visibility = View.GONE
                }
            }
        }
    }

    // RequireLogin: the ring while /auth/me decides whether this TV is already signed in.
    private fun checkingColumn() =
        LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            val size = L.dp(context, 28f).toInt()
            addView(Spinner(context), LinearLayout.LayoutParams(size, size).apply { gravity = Gravity.CENTER_HORIZONTAL })
            addView(
                L.note(context).apply {
                    text = "Checking your login"
                    gravity = Gravity.CENTER
                },
                LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.dp(context, 16f).toInt() },
            )
        }

    private fun openLibrary() {
        startActivity(Intent(this, LibraryActivity::class.java))
        finish()
    }

    private fun shownCode(code: String): String {
        val raw = code.replace("-", "").replace(" ", "")
        return if (raw.length == 8) raw.substring(0, 4) + "-" + raw.substring(4) else raw
    }

    // The code in the site's colours: dark rounded modules on ink, rounded eyes,
    // and the PixelCloud mark in the middle. Level H leaves room for the mark many times over.
    private fun qrBitmap(text: String): Bitmap {
        val m =
            QRCodeWriter().encode(
                text,
                BarcodeFormat.QR_CODE,
                0,
                0,
                mapOf(EncodeHintType.ERROR_CORRECTION to ErrorCorrectionLevel.H, EncodeHintType.MARGIN to 0),
            )
        val n = m.width
        val cell = 16f
        val quiet = 2
        val size = ((n + quiet * 2) * cell).toInt()
        val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val c = android.graphics.Canvas(bmp)
        val p = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG)

        fun box(
            x0: Float,
            y0: Float,
            side: Float,
            r: Float,
            color: Int,
        ) {
            p.color = color
            c.drawRoundRect(x0, y0, x0 + side, y0 + side, r, r, p)
        }
        box(0f, 0f, size.toFloat(), cell * 1.5f, L.ink)
        val at = { i: Int -> (i + quiet) * cell }
        // The middle tile: an odd number of modules, about a fifth of the side.
        val tile = (n / 5) or 1
        val t0 = (n - tile) / 2

        fun inEye(
            x: Int,
            y: Int,
        ) = (x < 7 && y < 7) || (x >= n - 7 && y < 7) || (x < 7 && y >= n - 7)

        fun inTile(
            x: Int,
            y: Int,
        ) = x in t0 - 1 until t0 + tile + 1 && y in t0 - 1 until t0 + tile + 1
        val gap = cell * 0.08f
        for (y in 0 until n) for (x in 0 until n) {
            if (!m.get(x, y) || inEye(x, y) || inTile(x, y)) continue
            box(at(x) + gap, at(y) + gap, cell - gap * 2, cell * 0.3f, L.ground)
        }
        for ((ex, ey) in listOf(0 to 0, n - 7 to 0, 0 to n - 7)) {
            box(at(ex), at(ey), cell * 7, cell * 2f, L.ground)
            box(at(ex) + cell, at(ey) + cell, cell * 5, cell * 1.4f, L.ink)
            box(at(ex) + cell * 2, at(ey) + cell * 2, cell * 3, cell * 0.9f, L.ground)
        }
        // The mark (SiteLook.logo) on a dark tile: ink block, ember square, small ink block.
        val tx = at(t0)
        val ts = tile * cell
        box(tx, tx, ts, cell * 1.4f, L.ground)
        val u = ts * 0.7f / 16f
        val ox = tx + (ts - 16 * u) / 2f
        val oy = tx + (ts - 12 * u) / 2f - 4 * u
        p.color = L.ink
        c.drawRect(ox, oy + 8 * u, ox + 8 * u, oy + 16 * u, p)
        p.color = L.ember
        c.drawRect(ox + 8 * u, oy + 4 * u, ox + 16 * u, oy + 12 * u, p)
        p.color = L.ink
        c.drawRect(ox + 12 * u, oy + 12 * u, ox + 16 * u, oy + 16 * u, p)
        return bmp
    }

    private companion object {
        const val POLL_MS = 2000L
    }
}
