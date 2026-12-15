package org.pixelcloud.tv.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.GradientDrawable
import android.view.View
import android.view.ViewTreeObserver
import android.widget.GridView
import android.widget.ScrollView

// A cover is ringed on its own edge (GameCard, data-ring-flush). Anything else keeps the gap.
const val RING_FLUSH = "ring-flush"

// FocusRing.tsx: one layer over the page draws the same ring around whatever has the pad's focus.
// Two solid ember lines, rounded to the control. A single stroke on the control is not this ring.
class FocusRingView(ctx: Context) : View(ctx) {
    private val paint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            color = SiteLook.ember
        }
    private var ring: Ring? = null

    private data class Ring(val box: RectF, val radius: Float, val clip: RectF?)

    private val before =
        ViewTreeObserver.OnPreDrawListener {
            val next = measure()
            if (next != ring) {
                ring = next
                invalidate()
            }
            true
        }

    init {
        isFocusable = false
        isClickable = false
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        setWillNotDraw(false)
    }

    override fun onTouchEvent(event: android.view.MotionEvent) = false

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        viewTreeObserver.addOnPreDrawListener(before)
    }

    override fun onDetachedFromWindow() {
        viewTreeObserver.removeOnPreDrawListener(before)
        super.onDetachedFromWindow()
    }

    override fun onDraw(c: Canvas) {
        val r = ring ?: return
        val line = SiteLook.px(context, LINE)
        val between = SiteLook.px(context, BETWEEN)
        paint.strokeWidth = line
        c.save()
        r.clip?.let { c.clipRect(it) }
        stroke(c, r.box, line / 2f, r.radius)
        stroke(c, r.box, line / 2f + between, (r.radius - between).coerceAtLeast(0f))
        c.restore()
    }

    private fun stroke(
        c: Canvas,
        box: RectF,
        inset: Float,
        radius: Float,
    ) {
        val r = RectF(box)
        r.inset(inset, inset)
        if (r.width() <= 0f || r.height() <= 0f) return
        c.drawRoundRect(r, radius, radius, paint)
    }

    // The grid keeps the focus itself and marks the chosen card selected: the ring goes on the card.
    private fun target(): View? {
        val f = rootView.findFocus() ?: return null
        if (f === this || !f.isShown || f.width == 0 || f.height == 0) return null
        if (f is GridView) return f.selectedView?.takeIf { it.isShown && it.width > 0 }
        return f
    }

    private fun measure(): Ring? {
        val v = target() ?: return null
        val loc = IntArray(2)
        val mine = IntArray(2)
        v.getLocationOnScreen(loc)
        getLocationOnScreen(mine)
        val flush = v.tag == RING_FLUSH
        val offset = if (flush) 0f else SiteLook.px(context, OFFSET)
        val h = snap(v.height.toFloat())
        val dy = (h - v.height) / 2f + offset
        val dx = (if (!flush && v.height <= SiteLook.px(context, 48f) && bare(v)) SiteLook.px(context, SIDE) else 0f) + offset
        val box =
            RectF(
                loc[0] - mine[0] - dx,
                loc[1] - mine[1] - dy,
                loc[0] - mine[0] + v.width + dx,
                loc[1] - mine[1] + v.height + dy,
            )
        val radius = maxOf(cornerOf(v), SiteLook.px(context, 6f)) + offset
        return Ring(box, minOf(radius, box.height() / 2f), clipOf(v, mine))
    }

    // Snaps a control's height to one of the two ring sizes; larger things keep their own.
    private fun snap(h: Float): Float {
        val a = SiteLook.px(context, 36f)
        val b = SiteLook.px(context, 48f)
        return when {
            h <= a -> a
            h <= b -> b
            else -> h
        }
    }

    // A control with no fill of its own and no side padding: a text link. It gets the side margin.
    private fun bare(v: View): Boolean {
        val bg = v.background?.current
        val filled =
            when (bg) {
                null -> false
                is ColorDrawable -> Color.alpha(bg.color) != 0
                is GradientDrawable -> bg.color?.let { Color.alpha(it.defaultColor) != 0 } ?: false
                else -> true
            }
        // px-2 is 8 site px. toInt() is one pixel under the float, so compare with a pixel of slack:
        // a link that already has that padding is not a bare line of text.
        return !filled && v.paddingLeft + 1f < SiteLook.px(context, 8f)
    }

    private fun cornerOf(v: View): Float {
        val bg = v.background?.current
        return if (bg is GradientDrawable) bg.cornerRadius else 0f
    }

    // Inside a scroll box the ring is cut to that box, with room for itself (FocusRing's clip).
    private fun clipOf(
        v: View,
        mine: IntArray,
    ): RectF? {
        var p = v.parent
        while (p is View) {
            if (p is GridView || p is ScrollView) {
                val loc = IntArray(2)
                p.getLocationOnScreen(loc)
                val room = SiteLook.px(context, OFFSET + 4f)
                return RectF(
                    loc[0] - mine[0] - room,
                    loc[1] - mine[1] - room,
                    loc[0] - mine[0] + p.width + room,
                    loc[1] - mine[1] + p.height + room,
                )
            }
            p = p.parent
        }
        return null
    }

    private companion object {
        const val OFFSET = 5f
        const val LINE = 1.5f
        const val BETWEEN = 3f
        const val SIDE = 6f
    }
}
