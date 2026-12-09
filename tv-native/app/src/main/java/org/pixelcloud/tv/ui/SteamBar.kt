package org.pixelcloud.tv.ui

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.drawable.GradientDrawable
import android.view.Gravity
import android.view.View
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import org.pixelcloud.tv.R
import org.pixelcloud.tv.lib.SITE_HOST
import org.pixelcloud.tv.lib.ago
import org.pixelcloud.tv.lib.refreshedAt
import org.pixelcloud.tv.model.SteamLibrary

// SteamBar.tsx in the steam mode: where the player's Steam games stand — not linked, Steam silent, a hidden
// profile, or when the list was last asked for. Linking needs Steam's sign-in in a browser, so the TV sends
// the player to the site; the privacy links lead outside and stay on the site too.
class SteamBar(ctx: Context, private val refresh: () -> Unit) : LinearLayout(ctx) {
    // The site's linked line is a text action, not a framed button: "Refresh", h-9. The library
    // puts this whole bar on the right of the search. A notice (not linked, hidden, Steam silent)
    // stays inside the bar and is laid out under the search.
    val refreshButton: View = textRefresh("Refresh")

    // A busy bar ignores its buttons but keeps them enabled: a disabled one drops the focus.
    private var busy = false

    init {
        orientation = HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
    }

    fun show(
        steam: SteamLibrary?,
        busy: Boolean = false,
    ) {
        val keep = findFocus()
        removeAllViews()
        background = null
        setPadding(0, 0, 0, 0)
        gravity = Gravity.CENTER_VERTICAL or Gravity.END
        this.busy = busy
        refreshButton.alpha = if (busy) 0.45f else 1f

        fun button(label: String) =
            SiteLook.button(context, label, SiteLook.Variant.QUIET, R.drawable.ic_refresh_cw).apply {
                alpha = if (busy) 0.45f else 1f
                setOnClickListener { if (!this@SteamBar.busy) refresh() }
            }
        // Try again / Check again stay in the notice. The linked line is the status and Refresh,
        // one row, short enough to sit beside the search.
        val again: android.view.View? =
            when {
                steam == null || !steam.linked -> {
                    refreshButton.visibility = GONE
                    notice("Link your Steam account on $SITE_HOST → Account.")
                    null
                }
                steam.unavailable -> {
                    refreshButton.visibility = GONE
                    button("Try again").also {
                        notice("Steam did not tell us your games. You can still start one: Steam checks it.", it)
                    }
                }
                !steam.visible -> {
                    refreshButton.visibility = GONE
                    button("Check again").also {
                        notice(
                            "Your Steam profile hides your games, so we can't tell which ones you own. Set “Game details” to Public, then check again.",
                            it,
                        )
                    }
                }
                else -> {
                    gravity = Gravity.CENTER_VERTICAL
                    val at = refreshedAt(steam)
                    addView(
                        SiteLook.body(context, if (at != null) "Steam · ${ago(at)}" else "Steam", 13f, SiteLook.muted).apply {
                            isSingleLine = true
                        },
                    )
                    refreshButton.visibility = VISIBLE
                    addView(
                        refreshButton,
                        LayoutParams(-2, -2).apply {
                            leftMargin = SiteLook.px(context, 12f).toInt()
                        },
                    )
                    if (keep === refreshButton) refreshButton.requestFocus()
                    null
                }
            }
        if (again != null && keep != null) again.requestFocus()
    }

    // SteamBar.tsx linked row: icon and "Refresh", ink at 85%, no frame. A Button kept the
    // theme's border around the word. Busy fades it (disabled:opacity-45).
    private fun textRefresh(label: String) =
        LinearLayout(context).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            isFocusable = true
            isClickable = true
            descendantFocusability = FOCUS_BLOCK_DESCENDANTS
            val h = SiteLook.px(context, 36f).toInt()
            minimumHeight = h
            val ink = (SiteLook.ink and 0x00FFFFFF) or 0xD9000000.toInt()
            val s = SiteLook.px(context, 14f).toInt()
            addView(
                ImageView(context).apply {
                    setImageResource(R.drawable.ic_refresh_cw)
                    imageTintList = ColorStateList.valueOf(ink)
                },
                LayoutParams(s, s),
            )
            addView(
                TextView(context).apply {
                    text = label
                    textSize = SiteLook.textPx(context, 13f)
                    typeface = SiteLook.font(context, 600)
                    setTextColor(ink)
                    includeFontPadding = false
                },
                LayoutParams(-2, -2).apply { leftMargin = SiteLook.px(context, 6f).toInt() },
            )
            setOnClickListener { if (!busy) refresh() }
        }

    // Notice: a strip on the surface, the words left and the action right.
    private fun notice(
        text: String,
        action: android.view.View? = null,
    ) {
        gravity = Gravity.CENTER_VERTICAL
        background =
            GradientDrawable().apply {
                setColor(SiteLook.surface)
                cornerRadius = SiteLook.px(context, 10f)
            }
        val v = SiteLook.px(context, 14f).toInt()
        val p = SiteLook.px(context, 16f).toInt()
        setPadding(p, v, p, v)
        addView(SiteLook.body(context, text, 14f, (SiteLook.ink and 0x00FFFFFF) or 0xD9000000.toInt()), LayoutParams(0, -2, 1f))
        if (action != null) {
            addView(
                action,
                LayoutParams(-2, SiteLook.buttonHeight(context, SiteLook.Variant.QUIET)).apply {
                    leftMargin = SiteLook.px(context, 16f).toInt()
                },
            )
        }
    }
}
