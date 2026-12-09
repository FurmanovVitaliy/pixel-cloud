package org.pixelcloud.tv.ui

import android.animation.ObjectAnimator
import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import org.pixelcloud.tv.R
import org.pixelcloud.tv.lib.KeyboardState

// KeyboardSheet is components/PadKeyboard.tsx: A on a
// field opens it from the foot of the screen over a dimmed one; the d-pad walks the keys, A types. Steam's
// buttons: X deletes, Y is a space, LT shifts, RT switches letters and symbols, Start is Done, B closes.
// Android's own keyboard never opens in the app.
class KeyboardSheet(private val ctx: Context, private val root: FrameLayout) {
    private val L = SiteLook
    private var field: TextField? = null
    private var state = KeyboardState()
    private val keys = ArrayList<List<TextView>>()
    private lateinit var name: TextView
    private lateinit var typed: TextView
    private lateinit var shiftKey: View
    private lateinit var symbolsKey: TextView

    // The screen behind keeps no focus while the sheet is open: the d-pad stays on the keys.
    private val blocked = ArrayList<Pair<ViewGroup, Int>>()

    private val overlay: FrameLayout =
        FrameLayout(ctx).apply {
            setBackgroundColor(0x80000000.toInt())
            isClickable = true
            visibility = View.GONE
            addView(sheet(), FrameLayout.LayoutParams(-1, -2, Gravity.BOTTOM))
        }

    init {
        root.addView(overlay, FrameLayout.LayoutParams(-1, -1))
    }

    val isOpen get() = field != null

    fun open(f: TextField) {
        field = f
        state = KeyboardState(f.value, f.maxLength)
        name.text = f.label.ifEmpty { f.hint.ifEmpty { "Text" } }
        for (i in 0 until root.childCount) {
            val v = root.getChildAt(i)
            if (v !== overlay && v is ViewGroup) {
                blocked += v to v.descendantFocusability
                v.descendantFocusability = ViewGroup.FOCUS_BLOCK_DESCENDANTS
            }
        }
        overlay.bringToFront()
        overlay.visibility = View.VISIBLE
        show()
        // The pad starts on the first letter.
        keys[1][0].requestFocus()
    }

    fun close() {
        val f = field ?: return
        field = null
        overlay.visibility = View.GONE
        for ((v, was) in blocked) v.descendantFocusability = was
        blocked.clear()
        f.box.requestFocus()
    }

    private fun done() {
        val f = field ?: return
        close()
        f.onSubmit()
    }

    // onKey takes the pad's and the remote's buttons while the sheet is open; the screen calls it first
    // from dispatchKeyEvent. The press goes by on the release; its down is taken too.
    fun onKey(e: KeyEvent): Boolean {
        if (!isOpen) return false
        val act: (() -> Unit)? =
            when (e.keyCode) {
                KeyEvent.KEYCODE_BUTTON_X -> ::erase
                KeyEvent.KEYCODE_BUTTON_Y -> {
                    { edit { state.space() } }
                }
                KeyEvent.KEYCODE_BUTTON_L2 -> {
                    {
                        state.toggleShift()
                        show()
                    }
                }
                KeyEvent.KEYCODE_BUTTON_R2 -> {
                    {
                        state.toggleSymbols()
                        show()
                    }
                }
                KeyEvent.KEYCODE_BUTTON_START, KeyEvent.KEYCODE_MENU -> ::done
                KeyEvent.KEYCODE_BUTTON_B, KeyEvent.KEYCODE_BACK, KeyEvent.KEYCODE_ESCAPE -> ::close
                else -> null
            }
        if (act == null) return false
        if (e.action == KeyEvent.ACTION_UP) act()
        return true
    }

    private fun erase() = edit { state.erase() }

    private fun edit(change: () -> Unit) {
        change()
        field?.value = state.value
        show()
    }

    private fun show() {
        val rows = state.rows()
        for (r in rows.indices) for (c in rows[r].indices) keys[r][c].text = state.label(rows[r][c])
        shiftKey.isActivated = state.shift
        symbolsKey.text = if (state.symbols) "abc" else "&123"
        typed.text = if (field?.secret == true) "•".repeat(state.value.length) else state.value
    }

    // The sheet keeps the size the site's keyboard had on the TV: its px, scaled to the window.
    private fun dp(v: Float) = L.px(ctx, v).toInt()

    private fun sp(v: Float) = L.textPx(ctx, v)

    private fun rounded(
        fill: Int,
        stroke: Int? = null,
        width: Float = 2f,
    ) = GradientDrawable().apply {
        setColor(fill)
        cornerRadius = dp(8f).toFloat()
        if (stroke != null) setStroke(dp(width), stroke)
    }

    // A key: raised, the site's focus ring in ember; an activated one (Shift on) and the primary one are ink.
    private fun keyBackground(primary: Boolean = false) =
        StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_focused), rounded(if (primary) Color.WHITE else L.raised))
            addState(intArrayOf(android.R.attr.state_activated), rounded(L.ink))
            addState(intArrayOf(), rounded(if (primary) L.ink else L.raised))
        }

    private fun key(
        text: String,
        size: Float = 18f,
    ) = TextView(ctx).apply {
        this.text = text
        textSize = sp(size)
        typeface = L.font(ctx, 600)
        setTextColor(L.ink)
        gravity = Gravity.CENTER
        isFocusable = true
        isClickable = true
        background = keyBackground()
    }

    // nav/PadHint: the pad's button named in a small frame.
    private fun hint(
        label: String,
        color: Int,
    ) = TextView(ctx).apply {
        text = label
        textSize = sp(10f)
        typeface = L.font(ctx, 600)
        setTextColor(color)
        setPadding(dp(4f), 0, dp(4f), 0)
        background =
            GradientDrawable().apply {
                cornerRadius = dp(4f).toFloat()
                setStroke(dp(1f), color and 0x66FFFFFF)
            }
    }

    // A key of the bottom row: an icon or a word, and the pad's button beside it.
    private fun special(
        word: String?,
        icon: Int?,
        pad: String,
        primary: Boolean = false,
        onPress: () -> Unit,
    ) = LinearLayout(ctx).apply {
        gravity = Gravity.CENTER
        isFocusable = true
        isClickable = true
        background = keyBackground(primary)
        val ink = if (primary) L.ground else L.ink
        if (icon != null) {
            addView(
                android.widget.ImageView(ctx).apply {
                    setImageResource(icon)
                    setColorFilter(ink)
                },
                LinearLayout.LayoutParams(dp(20f), dp(20f)),
            )
        }
        if (word != null) {
            addView(
                TextView(ctx).apply {
                    text = word.uppercase()
                    textSize = sp(13f)
                    typeface = L.font(ctx, 600)
                    letterSpacing = 0.04f
                    setTextColor(if (primary) L.ground else (L.ink and 0x00FFFFFF) or 0xD9000000.toInt())
                    tag = "word"
                },
            )
        }
        addView(hint(pad, ink), LinearLayout.LayoutParams(-2, -2).apply { leftMargin = dp(8f) })
        setOnClickListener { onPress() }
    }

    private fun sheet(): View {
        val col =
            LinearLayout(ctx).apply {
                orientation = LinearLayout.VERTICAL
                setPadding(dp(16f), dp(16f), dp(16f), dp(20f))
            }
        // The field's name and what is typed so far, with Close beside them.
        val head = LinearLayout(ctx).apply { gravity = Gravity.BOTTOM }
        val info = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
        name =
            TextView(ctx).apply {
                textSize = sp(13f)
                typeface = L.font(ctx, 500)
                setTextColor(L.muted)
            }
        info.addView(name)
        val box =
            LinearLayout(ctx).apply {
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(16f), 0, dp(16f), 0)
                background =
                    GradientDrawable().apply {
                        setColor(L.ground)
                        cornerRadius = dp(8f).toFloat()
                        setStroke(dp(1f), L.line)
                    }
            }
        typed =
            TextView(ctx).apply {
                textSize = sp(17f)
                typeface = L.font(ctx, 500)
                setTextColor(L.ink)
                isSingleLine = true
                ellipsize = android.text.TextUtils.TruncateAt.START
                // The caret follows the text; a long text gives up its start.
                maxWidth = dp(760f)
            }
        box.addView(typed, LinearLayout.LayoutParams(-2, -2))
        val caret = View(ctx).apply { setBackgroundColor(L.ember) }
        box.addView(caret, LinearLayout.LayoutParams(dp(2f), dp(20f)).apply { leftMargin = dp(1f) })
        ObjectAnimator.ofFloat(caret, View.ALPHA, 1f, 0.2f).apply {
            duration = 1000
            repeatMode = ValueAnimator.REVERSE
            repeatCount = ValueAnimator.INFINITE
            start()
        }
        info.addView(box, LinearLayout.LayoutParams(-1, dp(44f)).apply { topMargin = dp(4f) })
        head.addView(info, LinearLayout.LayoutParams(0, -2, 1f))
        val close =
            LinearLayout(ctx).apply {
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(12f), 0, dp(12f), 0)
                isFocusable = true
                isClickable = true
                background = rounded(Color.TRANSPARENT)
                addView(hint("B", L.muted))
                addView(
                    TextView(ctx).apply {
                        text = "CLOSE"
                        textSize = sp(13f)
                        typeface = L.font(ctx, 600)
                        letterSpacing = 0.04f
                        setTextColor(L.muted)
                    },
                    LinearLayout.LayoutParams(-2, -2).apply { leftMargin = dp(8f) },
                )
                setOnClickListener { close() }
            }
        head.addView(close, LinearLayout.LayoutParams(-2, dp(44f)).apply { leftMargin = dp(16f) })
        col.addView(head)

        // Four rows of ten keys.
        for (r in 0 until 4) {
            val row = LinearLayout(ctx)
            val list = ArrayList<TextView>()
            for (c in 0 until 10) {
                val k = key("")
                k.setOnClickListener { edit { state.type(state.rows()[r][c]) } }
                row.addView(k, LinearLayout.LayoutParams(0, dp(48f), 1f).apply { if (c > 0) leftMargin = dp(6f) })
                list += k
            }
            keys += list
            col.addView(row, LinearLayout.LayoutParams(-1, -2).apply { topMargin = dp(if (r == 0) 16f else 6f) })
        }
        // Shift, symbols, a wide space, delete and Done.
        val bottom = LinearLayout(ctx)
        shiftKey =
            special(null, R.drawable.ic_arrow_big_up, "LT") {
                state.toggleShift()
                show()
            }
        val symbols =
            special("&123", null, "RT") {
                state.toggleSymbols()
                show()
            }
        symbolsKey = symbols.findViewWithTag("word")
        val parts =
            listOf(
                shiftKey to 1f,
                symbols to 1f,
                special("Space", null, "Y") { edit { state.space() } } to 3f,
                special(null, R.drawable.ic_delete, "X") { erase() } to 1f,
                special("Done", null, "☰", primary = true) { done() } to 1.2f,
            )
        parts.forEachIndexed { i, (v, w) ->
            bottom.addView(v, LinearLayout.LayoutParams(0, dp(48f), w).apply { if (i > 0) leftMargin = dp(6f) })
        }
        col.addView(bottom, LinearLayout.LayoutParams(-1, -2).apply { topMargin = dp(6f) })

        // The sheet on the surface colour with a line along its top.
        return LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(L.surface)
            isClickable = true
            addView(View(ctx).apply { setBackgroundColor(L.line) }, LinearLayout.LayoutParams(-1, L.dp(ctx, 1f).toInt()))
            gravity = Gravity.CENTER_HORIZONTAL
            addView(col, LinearLayout.LayoutParams(dp(960f), -2))
        }
    }
}
