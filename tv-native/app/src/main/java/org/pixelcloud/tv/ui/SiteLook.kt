package org.pixelcloud.tv.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.StateListDrawable
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView
import org.pixelcloud.tv.lib.siteScale

// The site's look for the app's own screens (frontend/src/app/styles/tokens.css, frontend/src/shared/ui/, Logo.tsx). The site
// laid its TV pages out 1680 CSS px wide, so a size of the site is px(…), scaled to the window, not dp(…).
object SiteLook {
    val ground = Color.parseColor("#161616")
    val surface = Color.parseColor("#202020")
    val line = Color.parseColor("#343434")
    val ink = Color.parseColor("#f3f1ec")
    val muted = Color.parseColor("#a9a59d")
    val faint = Color.parseColor("#7b7871")
    val ember = Color.parseColor("#f5a524")
    val danger = Color.parseColor("#ff6b5e")
    val raised = Color.parseColor("#2a2a2a")
    val ok = Color.parseColor("#6fd39a")

    private val fonts = HashMap<Int, Typeface>()

    // Montserrat Variable at a weight (assets/montserrat.ttf, OFL): the weight set on the font's axis,
    // Typeface.create(…, weight) does not move a variable font's axis.
    fun font(
        ctx: Context,
        weight: Int,
    ): Typeface =
        fonts.getOrPut(weight) {
            Typeface.Builder(ctx.assets, "montserrat.ttf").setFontVariationSettings("'wght' $weight").setWeight(weight).build()
        }

    // How many dp one CSS px of the site is on this window (lib/SiteScale.kt).
    private fun scale(ctx: Context): Float {
        val dm = ctx.resources.displayMetrics
        return siteScale(dm.widthPixels, dm.density)
    }

    // px is a size of the site in the app's pixels.
    fun px(
        ctx: Context,
        v: Float,
    ) = dp(ctx, v * scale(ctx))

    // A drawable at a site size. TextView sizes a compound drawable from its intrinsic size, so
    // setBounds alone leaves a 24 dp icon in a 36 px field.
    fun icon(
        ctx: Context,
        res: Int,
        sizePx: Float,
    ): Drawable {
        val src = ctx.getDrawable(res)!!.mutate()
        val px = px(ctx, sizePx).toInt().coerceAtLeast(1)
        // A tint applied while the vector still has empty bounds caches a blank bitmap, so the
        // icon then takes its padding and draws nothing (the search glass, the card star).
        src.setBounds(0, 0, px, px)
        return object : Drawable() {
            override fun draw(canvas: Canvas) {
                src.bounds = bounds
                src.draw(canvas)
            }

            override fun getIntrinsicWidth() = px

            override fun getIntrinsicHeight() = px

            override fun setAlpha(alpha: Int) {
                src.alpha = alpha
            }

            override fun setColorFilter(colorFilter: android.graphics.ColorFilter?) {
                src.colorFilter = colorFilter
            }

            @Deprecated("Deprecated in Java")
            override fun getOpacity() = android.graphics.PixelFormat.TRANSLUCENT

            // The button's state reaches the vector, so a focused button's icon turns ink with its label.
            override fun isStateful() = src.isStateful

            override fun onStateChange(state: IntArray): Boolean = src.setState(state)

            override fun setTintList(tint: android.content.res.ColorStateList?) {
                if (src.bounds.isEmpty) src.setBounds(0, 0, px, px)
                src.setTintList(tint)
            }
            // setCompoundDrawablesRelative takes the bounds as they are: empty, the icon was 0×0 and every
            // button's icon (Log out, the lock of Not owned) was missing.
        }.apply { setBounds(0, 0, px, px) }
    }

    fun dp(
        ctx: Context,
        v: Float,
    ) = TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, ctx.resources.displayMetrics)

    private fun rounded(
        ctx: Context,
        fill: Int,
        stroke: Int? = null,
        strokeDp: Float = 1f,
    ) = GradientDrawable().apply {
        setColor(fill)
        cornerRadius = dp(ctx, 8f)
        if (stroke != null) setStroke(dp(ctx, strokeDp).toInt(), stroke)
    }

    // The focus ring: ember around the control, as the site's FocusRing draws it.
    private fun focusable(
        normal: GradientDrawable,
        focused: GradientDrawable,
    ) = StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_focused), focused)
        addState(intArrayOf(), normal)
    }

    // Logo.tsx: the three pixels and PIXELCLOUD, bold, uppercase, spaced. site: at the site's TV size (px),
    // else at the login's own size (dp).
    fun logo(
        ctx: Context,
        site: Boolean = false,
    ) = LinearLayout(ctx).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        val at = { v: Float -> if (site) px(ctx, v) else dp(ctx, v) }
        val size = at(20f).toInt()
        addView(
            object : View(ctx) {
                val p = Paint(Paint.ANTI_ALIAS_FLAG)

                override fun onDraw(c: Canvas) {
                    val u = width / 20f
                    p.color = ink
                    c.drawRect(0f, 8 * u, 8 * u, 16 * u, p)
                    p.color = ember
                    c.drawRect(8 * u, 4 * u, 16 * u, 12 * u, p)
                    p.color = ink
                    c.drawRect(12 * u, 12 * u, 16 * u, 16 * u, p)
                }
            },
            LinearLayout.LayoutParams(size, size),
        )
        addView(
            TextView(ctx).apply {
                text = "PIXELCLOUD"
                setTextColor(ink)
                textSize = if (site) textPx(ctx, 17f) else 17f
                typeface = font(ctx, 700)
                letterSpacing = 0.06f
            },
            LinearLayout.LayoutParams(-2, -2).apply { leftMargin = at(8f).toInt() },
        )
    }

    fun h1(
        ctx: Context,
        text: String,
    ) = TextView(ctx).apply {
        this.text = text
        setTextColor(ink)
        textSize = 40f
        typeface = font(ctx, 700)
        letterSpacing = -0.02f
    }

    // A field's box: a line round it, ember once focused.
    // The ring is drawn over the page (FocusRingView), so a field does not paint its own ember stroke.
    fun fieldBackground(ctx: Context) = focusable(rounded(ctx, surface, line), rounded(ctx, surface, line))

    // ui.tsx — Button primary: the white pill, the one action of the screen.
    fun primary(
        ctx: Context,
        text: String,
    ) = Button(ctx).apply {
        this.text = text.uppercase()
        isAllCaps = false
        setTextColor(ground)
        textSize = 15f
        typeface = font(ctx, 600)
        letterSpacing = 0.04f
        stateListAnimator = null
        background =
            StateListDrawable().apply {
                addState(intArrayOf(-android.R.attr.state_enabled), rounded(ctx, raised))
                addState(intArrayOf(android.R.attr.state_focused), rounded(ctx, Color.WHITE))
                addState(intArrayOf(), rounded(ctx, ink))
            }
    }

    fun note(
        ctx: Context,
        color: Int = muted,
    ) = TextView(ctx).apply {
        setTextColor(color)
        textSize = 14f
        typeface = font(ctx, 500)
    }

    // ── The site's sizes on the TV (px of the site, scaled to the window) ──

    // textPx is a font size of the site, in sp, for textSize. The system font scale still applies.
    fun textPx(
        ctx: Context,
        v: Float,
    ) = v * scale(ctx)

    private fun box(
        ctx: Context,
        fill: Int,
        stroke: Int? = null,
        strokePx: Float = 1f,
        radiusPx: Float = 8f,
    ) = GradientDrawable().apply {
        setColor(fill)
        cornerRadius = px(ctx, radiusPx)
        if (stroke != null) setStroke(maxOf(1, px(ctx, strokePx).toInt()), stroke)
    }

    enum class Variant { PRIMARY, OUTLINE, GHOST, QUIET }

    // The height of a button of the variant (ui.tsx: h-12, quiet h-9), in pixels.
    fun buttonHeight(
        ctx: Context,
        v: Variant,
    ) = px(ctx, if (v == Variant.QUIET) 36f else 48f).toInt()

    // A colour at an opacity, as Tailwind's text-danger/85.
    private fun withAlpha(
        color: Int,
        alpha: Float,
    ): Int {
        val a = (alpha * 255f).toInt().coerceIn(0, 255)
        return (color and 0x00FFFFFF) or (a shl 24)
    }

    // ui.tsx — Button: primary is the white pill, the one action of the screen; outline every framed
    // secondary action; ghost a quiet text button; quiet the smallest. Upper case, spaced; the focus ring
    // is ember (FocusRing). An icon (a drawable of res/drawable) goes before the word.
    // textTone, when set, is the label colour (AccountPage's text-danger on End session): 85% at rest,
    // the full colour when focused, the same way hover:text-danger replaces the quiet label.
    fun button(
        ctx: Context,
        text: String,
        v: Variant = Variant.PRIMARY,
        icon: Int? = null,
        textTone: Int? = null,
    ) = Button(ctx).apply {
        this.text = text.uppercase()
        isAllCaps = false
        gravity = Gravity.CENTER
        typeface = font(ctx, 600)
        letterSpacing = 0.04f
        textSize = textPx(ctx, if (v == Variant.PRIMARY || v == Variant.GHOST) 15f else 13f)
        stateListAnimator = null
        minHeight = 0
        minimumHeight = 0
        minWidth = 0
        minimumWidth = 0
        val pad = px(ctx, 20f).toInt()
        setPadding(pad, 0, pad, 0)
        val (fill, stroke, ink) =
            when (v) {
                Variant.PRIMARY -> Triple(ink, null, ground)
                Variant.OUTLINE -> Triple(ground, line, SiteLook.ink)
                Variant.GHOST -> Triple(Color.TRANSPARENT, null, SiteLook.ink)
                Variant.QUIET -> Triple(ground, line, muted)
            }
        val label = textTone ?: ink
        setTextColor(
            android.content.res.ColorStateList(
                arrayOf(intArrayOf(-android.R.attr.state_enabled), intArrayOf(android.R.attr.state_focused), intArrayOf()),
                intArrayOf(
                    if (v == Variant.PRIMARY && textTone == null) muted else withAlpha(label, 0x73 / 255f),
                    textTone ?: if (v == Variant.QUIET) SiteLook.ink else ink,
                    if (textTone != null) withAlpha(textTone, 0.85f) else ink,
                ),
            ),
        )
        background =
            StateListDrawable().apply {
                addState(intArrayOf(-android.R.attr.state_enabled), box(ctx, if (v == Variant.PRIMARY) raised else fill, stroke))
                addState(
                    intArrayOf(android.R.attr.state_focused),
                    box(
                        ctx,
                        when (v) {
                            Variant.PRIMARY -> Color.WHITE
                            Variant.GHOST -> 0x14FFFFFF
                            else -> surface
                        },
                    ),
                )
                addState(intArrayOf(), box(ctx, fill, stroke))
            }
        if (icon != null) {
            setCompoundDrawablesRelative(SiteLook.icon(ctx, icon, 16f), null, null, null)
            compoundDrawablePadding = px(ctx, 8f).toInt()
            compoundDrawableTintList = textColors
        }
    }

    // index.css — text-h1 / text-h2 at the TV's width (clamped to 40 and 24 px).
    fun title(
        ctx: Context,
        text: String,
    ) = TextView(ctx).apply {
        this.text = text
        setTextColor(ink)
        textSize = textPx(ctx, 40f)
        typeface = font(ctx, 700)
        letterSpacing = -0.02f
    }

    fun h2(
        ctx: Context,
        text: String,
    ) = TextView(ctx).apply {
        this.text = text
        setTextColor(ink)
        textSize = textPx(ctx, 24f)
        typeface = font(ctx, 700)
        letterSpacing = -0.01f
    }

    // A line of text of the site: 15 px, ink, unless said.
    fun body(
        ctx: Context,
        text: String,
        sizePx: Float = 15f,
        color: Int = ink,
        weight: Int = 500,
    ) = TextView(ctx).apply {
        this.text = text
        setTextColor(color)
        textSize = textPx(ctx, sizePx)
        typeface = font(ctx, weight)
    }

    // ui.tsx — Alert: an error or a success on a tint of its colour.
    fun alert(
        ctx: Context,
        text: String,
        error: Boolean = true,
    ) = TextView(ctx).apply {
        this.text = text
        textSize = textPx(ctx, 14f)
        typeface = font(ctx, 500)
        setTextColor(Color.parseColor(if (error) "#ffc9c3" else "#c6f1d7"))
        val pad = px(ctx, 12f).toInt()
        setPadding(px(ctx, 16f).toInt(), pad, px(ctx, 16f).toInt(), pad)
        background = box(ctx, ((if (error) danger else ok) and 0x00FFFFFF) or 0x1F000000, radiusPx = 12f)
    }

    // LibraryPage.tsx — Chip: h-8 pill, ember/10 fill, ember/50 stroke, pl-3, a 24 px remove
    // control (pr-1) whose 14 px X sits at ink/70. A takes the filter off. Focus is the page ring.
    fun chip(
        ctx: Context,
        text: String,
    ) = Button(ctx).apply {
        this.text = text
        isAllCaps = false
        gravity = Gravity.CENTER_VERTICAL
        textSize = textPx(ctx, 13f)
        typeface = font(ctx, 600)
        setTextColor(ink)
        stateListAnimator = null
        backgroundTintList = null
        minHeight = 0
        minimumHeight = 0
        minWidth = 0
        minimumWidth = 0
        val inset = px(ctx, 5f).toInt()
        setPadding(px(ctx, 12f).toInt(), 0, px(ctx, 4f).toInt() + inset, 0)
        background = box(ctx, (ember and 0x00FFFFFF) or 0x1A000000, (ember and 0x00FFFFFF) or 0x80000000.toInt(), radiusPx = 999f)
        setCompoundDrawablesRelative(null, null, icon(ctx, org.pixelcloud.tv.R.drawable.ic_x, 14f), null)
        compoundDrawablePadding = px(ctx, 4f).toInt() + inset
        compoundDrawableTintList = android.content.res.ColorStateList.valueOf((ink and 0x00FFFFFF) or 0xB3000000.toInt())
    }

    // nav/PadHint: a gamepad button's name in a small frame beside what it does.
    fun padHint(
        ctx: Context,
        label: String,
        color: Int = muted,
    ) = TextView(ctx).apply {
        text = label
        textSize = textPx(ctx, 10f)
        typeface = font(ctx, 700)
        letterSpacing = 0.04f
        setTextColor(color)
        gravity = Gravity.CENTER
        minWidth = px(ctx, 28f).toInt()
        minimumWidth = minWidth
        setPadding(px(ctx, 4f).toInt(), 0, px(ctx, 4f).toInt(), 0)
        background = box(ctx, Color.TRANSPARENT, if (color == muted) line else (color and 0x00FFFFFF) or 0x66000000, radiusPx = 5f)
    }
}
