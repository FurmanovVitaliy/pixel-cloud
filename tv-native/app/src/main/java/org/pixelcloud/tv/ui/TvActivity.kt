package org.pixelcloud.tv.ui

import android.app.Activity
import android.os.Bundle
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.inputmethod.InputMethodManager
import android.widget.FrameLayout
import org.pixelcloud.tv.Api
import org.pixelcloud.tv.ApiError
import org.pixelcloud.tv.PadMap
import org.pixelcloud.tv.Session
import org.pixelcloud.tv.keys.Keys

// TvActivity is what every screen of the app shares: the API and the keys ready, the whole screen, the app's
// own keyboard first to the buttons while open, Android's never shown, and Home on the
// pad closing the app outside the game.
abstract class TvActivity : Activity() {
    // The screen's keyboard, when it has fields.
    protected var keyboard: KeyboardSheet? = null

    // In the game Home is the game's (Steam's menu).
    protected open val homeCloses = true

    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        Api.init(this)
        Keys.init(this)
    }

    // The focus ring is a layer over the screen (FocusRing.tsx), so it is not clipped by a scroll box
    // and every control gets the same two lines.
    override fun setContentView(view: View) {
        val host = FrameLayout(this)
        host.addView(view, FrameLayout.LayoutParams(-1, -1))
        host.addView(FocusRingView(this), FrameLayout.LayoutParams(-1, -1))
        super.setContentView(host)
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (!hasFocus) return
        @Suppress("DEPRECATION")
        window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_FULLSCREEN or View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or
            View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
        (getSystemService(INPUT_METHOD_SERVICE) as InputMethodManager).hideSoftInputFromWindow(window.decorView.windowToken, 0)
    }

    // onApiError takes a failed call of the screen: a login that stays expired after Api.request's refresh
    // sends the player to the login. True when it did.
    fun onApiError(e: Throwable): Boolean {
        if ((e as? ApiError)?.status != 401) return false
        Session.logOut(this)
        return true
    }

    override fun dispatchKeyEvent(e: KeyEvent): Boolean {
        PadMap.note(e.device)
        if (keyboard?.onKey(e) == true) return true
        if (homeCloses && e.keyCode == KeyEvent.KEYCODE_BUTTON_MODE) {
            if (e.action == KeyEvent.ACTION_UP) finishAffinity()
            return true
        }
        return super.dispatchKeyEvent(e)
    }

    override fun dispatchGenericMotionEvent(ev: MotionEvent): Boolean {
        PadMap.note(ev.device)
        return super.dispatchGenericMotionEvent(ev)
    }
}
