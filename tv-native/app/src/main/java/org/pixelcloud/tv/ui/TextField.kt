package org.pixelcloud.tv.ui

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.drawable.GradientDrawable
import android.text.TextUtils
import android.view.Gravity
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView

// TextField is ui.tsx — Field without the TV's keyboard: the label over a 48 dp box on the surface colour.
// It is no EditText, so Android's keyboard has nothing to open on; A on it opens the app's own keyboard
// (KeyboardSheet). With an icon (the library's search) the box is 36 px tall and the
// icon sits on its left, as the site's search field.
class TextField(
    ctx: Context,
    val label: String,
    val secret: Boolean,
    val maxLength: Int = 256,
    val icon: Int? = null,
    val heightPx: Int = -1,
) : LinearLayout(ctx) {
    private val L = SiteLook

    // Called when the player presses the field; the screen opens its KeyboardSheet on it.
    var onOpen: (TextField) -> Unit = {}
    var onChange: (String) -> Unit = {}

    // Done on the keyboard: the field's form is sent, as PadKeyboard's requestSubmit.
    var onSubmit: () -> Unit = {}

    var hint: String = ""
        set(v) {
            field = v
            show()
        }

    var value: String = ""
        set(v) {
            val next = v.take(maxLength)
            if (next == field) return
            field = next
            show()
            onChange(next)
        }

    // heightPx > 0 is a field of the site (the library search): 14 px text, 8 px corners. The icon is
    // its own view at the site's left-4, so a tint never meets an empty vector.
    private val site = heightPx > 0

    val box =
        TextView(ctx).apply {
            textSize = if (site) L.textPx(ctx, 14f) else 15f
            typeface = L.font(ctx, 500)
            val pad = if (site) L.px(ctx, 16f).toInt() else L.dp(ctx, 16f).toInt()
            setPadding(pad, 0, pad, 0)
            gravity = Gravity.CENTER_VERTICAL
            isSingleLine = true
            ellipsize = TextUtils.TruncateAt.START
            includeFontPadding = !site
            isFocusable = true
            isClickable = true
            setOnClickListener { onOpen(this@TextField) }
        }

    init {
        orientation = VERTICAL
        if (label.isNotEmpty()) {
            addView(
                TextView(ctx).apply {
                    text = label
                    setTextColor(L.muted)
                    textSize = 13f
                    typeface = L.font(ctx, 500)
                },
                LayoutParams(-1, -2).apply { bottomMargin = L.dp(ctx, 6f).toInt() },
            )
        }
        box.background = if (site) searchBackground(ctx) else L.fieldBackground(ctx)
        val h = if (site) L.px(ctx, heightPx.toFloat()).toInt() else L.dp(ctx, 48f).toInt()
        val holder = FrameLayout(ctx)
        holder.addView(box, FrameLayout.LayoutParams(-1, -1))
        // The site's search: the glass is its own view at left-4, and the placeholder starts at pl-11.
        // A compound drawable tinted before it has bounds draws nothing and leaves the padding.
        if (icon != null) {
            val left = if (site) L.px(ctx, 16f).toInt() else L.dp(ctx, 16f).toInt()
            val iconPx = if (site) L.px(ctx, 18f).toInt() else L.dp(ctx, 18f).toInt()
            val gap = if (site) L.px(ctx, 10f).toInt() else L.dp(ctx, 10f).toInt()
            box.setPadding(left + iconPx + gap, 0, if (site) L.px(ctx, 16f).toInt() else L.dp(ctx, 16f).toInt(), 0)
            val glyph =
                ImageView(ctx).apply {
                    setImageResource(icon)
                    imageTintList = ColorStateList.valueOf(L.faint)
                }
            holder.addView(
                glyph,
                FrameLayout.LayoutParams(iconPx, iconPx, Gravity.CENTER_VERTICAL or Gravity.START).apply {
                    leftMargin = left
                },
            )
            box.setOnFocusChangeListener { _, has ->
                glyph.imageTintList = ColorStateList.valueOf(if (has) L.ember else L.faint)
            }
        }
        addView(holder, LayoutParams(-1, h))
        show()
    }

    // LibraryPage search: h-9, rounded-[8px], border-line, bg-surface.
    private fun searchBackground(ctx: Context) =
        GradientDrawable().apply {
            setColor(L.surface)
            cornerRadius = L.px(ctx, 8f)
            setStroke(maxOf(1, L.px(ctx, 1f).toInt()), L.line)
        }

    // shown is what the field shows: dots for a password, as the site's keyboard does.
    fun shown() = if (secret) "•".repeat(value.length) else value

    private fun show() {
        if (value.isEmpty()) {
            box.text = hint
            box.setTextColor(L.faint)
        } else {
            box.text = shown()
            box.setTextColor(L.ink)
        }
    }
}
