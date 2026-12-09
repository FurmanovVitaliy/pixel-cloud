package org.pixelcloud.tv.ui

import android.app.Activity
import android.content.Intent
import android.graphics.drawable.GradientDrawable
import android.os.Handler
import android.os.Looper
import android.text.TextUtils
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import org.pixelcloud.tv.PadMap
import org.pixelcloud.tv.R

// NavBar is components/Nav.tsx on the TV: the logo, Library, the bumpers' hint, and on the right the
// gamepad's light and the player's name to the account. Details and the other pages of the site are not
// in the app. LB and RB step between the two sections. The game page passes no
// open section: neither link is lit, LB opens the library and RB the account. The TV always plays with a
// gamepad, so the open section is marked by the focus ring only: the site's ember bar is not drawn
// (Nav.tsx hides it under [data-input=gamepad]). The bar itself is opaque ground: the page's dot field
// stays under the content, as the site's header covers it with bg-ground.
class NavBar(private val activity: Activity, private val current: Section?) : LinearLayout(activity) {
    enum class Section(val screen: String) {
        LIBRARY("org.pixelcloud.tv.LibraryActivity"),
        ACCOUNT("org.pixelcloud.tv.AccountActivity"),
    }

    private val L = SiteLook
    private val extra = FrameLayout(activity)
    private lateinit var name: TextView
    private lateinit var padDot: View
    private lateinit var padName: TextView
    private var libraryLink: View? = null
    private var accountLink: View? = null

    // The gamepad's light and name, as the site's PadIndicator: green while one is connected, grey and
    // "No gamepad" while none is. The name is the first two words, as the site's.
    private val padIndicator =
        LinearLayout(activity).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            padDot =
                View(activity).apply {
                    background =
                        GradientDrawable().apply {
                            shape = GradientDrawable.OVAL
                            setColor(L.faint)
                        }
                }
            addView(padDot, LayoutParams(L.px(activity, 8f).toInt(), L.px(activity, 8f).toInt()))
            padName =
                TextView(activity).apply {
                    text = "No gamepad"
                    textSize = L.textPx(activity, 13f)
                    typeface = L.font(activity, 600)
                    setTextColor(L.faint)
                    isSingleLine = true
                }
            addView(padName, LayoutParams(-2, -2).apply { leftMargin = L.px(activity, 8f).toInt() })
        }

    init {
        gravity = Gravity.CENTER_VERTICAL
        setBackgroundColor(L.ground)
        // lg:px-20 and sm:gap-7: the same inset as the page, 28 px between the logo and Library.
        val side = L.px(activity, 80f).toInt()
        setPadding(side, 0, side, 0)
        addView(L.logo(activity, site = true))
        addView(
            section("Library", Section.LIBRARY),
            LayoutParams(-2, L.px(activity, 40f).toInt()).apply {
                leftMargin = L.px(activity, 28f).toInt()
            },
        )
        addView(
            LinearLayout(activity).apply {
                addView(L.padHint(activity, "LB"))
                addView(L.padHint(activity, "RB"), LayoutParams(-2, -2).apply { leftMargin = L.px(activity, 4f).toInt() })
            },
            LayoutParams(-2, L.px(activity, 20f).toInt()).apply { leftMargin = L.px(activity, 12f).toInt() },
        )
        addView(View(activity), LayoutParams(0, 0, 1f))
        // The update sits left of the pad. sm:gap-5 between the pad and the account.
        addView(extra, LayoutParams(-2, -2))
        addView(padIndicator, LayoutParams(-2, -2).apply { rightMargin = L.px(activity, 20f).toInt() })
        addView(accountView(), LayoutParams(-2, -2))
    }

    // The player's name beside the account's icon, as the site shows it. Empty hides the name so the
    // focus ring stays tight around the icon alone.
    fun setUser(username: String) {
        if (username.isEmpty()) {
            name.visibility = View.GONE
        } else {
            name.text = username
            name.visibility = View.VISIBLE
        }
    }

    // A view on the right of the bar, left of the gamepad (the app's update). Its gap appears only
    // while it has a button.
    fun setExtra(v: View?) {
        extra.removeAllViews()
        if (v != null) {
            extra.addView(v)
            (extra.layoutParams as android.view.ViewGroup.MarginLayoutParams).rightMargin = L.px(activity, 20f).toInt()
        } else {
            (extra.layoutParams as android.view.ViewGroup.MarginLayoutParams).rightMargin = 0
        }
    }

    // The account: the player's name beside the icon, the focus ring tight around the content.
    private fun accountView(): View {
        val account =
            LinearLayout(activity).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                isFocusable = true
                isClickable = true
                val pad = L.px(activity, 8f).toInt()
                setPadding(pad, 0, pad, 0)
                name =
                    TextView(activity).apply {
                        textSize = L.textPx(activity, 15f)
                        typeface = L.font(activity, 600)
                        letterSpacing = 0.04f
                        setTextColor(L.ink)
                        isSingleLine = true
                        ellipsize = TextUtils.TruncateAt.END
                        maxEms = 12
                        visibility = View.GONE
                    }
                addView(name, LayoutParams(-2, -2).apply { rightMargin = L.px(activity, 8f).toInt() })
                addView(
                    ImageView(activity).apply {
                        setImageResource(R.drawable.ic_user)
                        setColorFilter(L.ink)
                    },
                    LayoutParams(L.px(activity, 18f).toInt(), L.px(activity, 18f).toInt()),
                )
                setOnClickListener { go(Section.ACCOUNT) }
            }
        accountLink = account
        return account
    }

    // A section's link: upper case, 15 px, ink at 75% unless open; the focus ring marks the focused one.
    private fun section(
        label: String,
        s: Section,
    ) = LinearLayout(activity).apply {
        gravity = Gravity.CENTER_VERTICAL
        isFocusable = true
        isClickable = true
        val pad = L.px(activity, 8f).toInt()
        setPadding(pad, 0, pad, 0)
        val open = s == current
        addView(
            TextView(activity).apply {
                text = label.uppercase()
                textSize = L.textPx(activity, 15f)
                typeface = L.font(activity, 600)
                letterSpacing = 0.04f
                setTextColor(if (open) L.ink else (L.ink and 0x00FFFFFF) or 0xBF000000.toInt())
                isSingleLine = true
                ellipsize = TextUtils.TruncateAt.END
                maxEms = 12
            },
        )
        setOnClickListener { go(s) }
        if (s == Section.LIBRARY) libraryLink = this
    }

    // After LB/RB the ring stays on the section that opened: the new screen asks for it.
    fun focusCurrent() {
        val link =
            when (current) {
                Section.LIBRARY -> libraryLink
                Section.ACCOUNT -> accountLink
                null -> null
            }
        link?.requestFocus()
    }

    private fun go(s: Section) {
        if (s == current) return
        pinSection = true
        activity.startActivity(
            Intent().setClassName(activity, s.screen)
                .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT or Intent.FLAG_ACTIVITY_SINGLE_TOP),
        )
    }

    // onKey takes LB and RB: the next or the previous section.
    fun onKey(e: KeyEvent): Boolean {
        val step =
            when (e.keyCode) {
                KeyEvent.KEYCODE_BUTTON_L1 -> -1
                KeyEvent.KEYCODE_BUTTON_R1 -> 1
                else -> return false
            }
        if (e.action == KeyEvent.ACTION_UP) {
            // A page with no open section (the game) steps out to one: LB back to the library, RB to the account.
            val dest =
                if (current == null) {
                    if (step < 0) Section.LIBRARY else Section.ACCOUNT
                } else {
                    val all = Section.entries
                    all[(all.indexOf(current) + step + all.size) % all.size]
                }
            go(dest)
        }
        return true
    }

    // The pad's light and name follow the connected device (PadIndicator): checked once a second.
    private val handler = Handler(Looper.getMainLooper())
    private val padTick =
        object : Runnable {
            override fun run() {
                updatePad()
                handler.postDelayed(this, 1000)
            }
        }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        handler.post(padTick)
    }

    override fun onDetachedFromWindow() {
        handler.removeCallbacks(padTick)
        super.onDetachedFromWindow()
    }

    // The last name shown: the line is drawn anew only when the pad changes, not every second.
    private var shownPad: String? = ""

    private fun updatePad() {
        val pad = PadMap.shownPad()
        if (pad?.name == shownPad) return
        shownPad = pad?.name
        padDot.background =
            GradientDrawable().apply {
                shape = GradientDrawable.OVAL
                setColor(if (pad != null) L.ok else L.faint)
            }
        padName.text = if (pad != null) PadMap.padTitle(pad.name) else "No gamepad"
        padName.setTextColor(if (pad != null) L.ok else L.faint)
    }

    companion object {
        // Set by LB/RB (or a tap on a section) so the screen that opens keeps the ring on its section
        // instead of moving it onto the first button of the page.
        var pinSection = false

        fun noteKey(e: KeyEvent) {
            if (e.action == KeyEvent.ACTION_DOWN &&
                e.keyCode != KeyEvent.KEYCODE_BUTTON_L1 && e.keyCode != KeyEvent.KEYCODE_BUTTON_R1
            ) {
                pinSection = false
            }
        }
    }
}
