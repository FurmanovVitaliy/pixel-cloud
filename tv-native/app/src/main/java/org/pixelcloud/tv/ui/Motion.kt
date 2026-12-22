package org.pixelcloud.tv.ui

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.view.View
import android.view.animation.LinearInterpolator
import android.view.animation.PathInterpolator

// The site's motion and texture (frontend/src/app/styles/tokens.css, frontend/src/shared/ui/PixelField.tsx).
object Motion {
    // --ease-out-expo.
    val outExpo = PathInterpolator(0.16f, 1f, 0.3f, 1f)

    // rise: content rises into place once, on load — 14 px up and in, 0.9 s, the i-th 70 ms later. The
    // blur of the site's rise has no cheap match on Android 11 and is left out.
    fun rise(
        v: View,
        i: Int = 0,
    ) {
        v.alpha = 0f
        v.translationY = SiteLook.px(v.context, 14f)
        v.animate().alpha(1f).translationY(0f).setDuration(900).setStartDelay(i * 70L).setInterpolator(outExpo).start()
    }
}

// Spinner is components/Spinner.tsx: a line ring with an ember quarter, one turn a second.
class Spinner(ctx: Context) : View(ctx) {
    private val stroke = SiteLook.dp(ctx, 2f)
    private val paint =
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = stroke
        }
    private val arc = RectF()
    private var angle = 0f
    private val spin =
        ValueAnimator.ofFloat(0f, 360f).apply {
            duration = 1000
            repeatCount = ValueAnimator.INFINITE
            interpolator = LinearInterpolator()
            addUpdateListener {
                angle = it.animatedValue as Float
                invalidate()
            }
        }

    override fun onVisibilityAggregated(isVisible: Boolean) {
        super.onVisibilityAggregated(isVisible)
        if (isVisible) {
            if (!spin.isStarted) spin.start()
        } else {
            spin.cancel()
        }
    }

    override fun onDetachedFromWindow() {
        spin.cancel()
        super.onDetachedFromWindow()
    }

    override fun onDraw(c: Canvas) {
        val inset = stroke / 2f
        arc.set(inset, inset, width - inset, height - inset)
        paint.color = SiteLook.line
        c.drawOval(arc, paint)
        // border-t-ember: the top quarter, travelling clockwise as animate-spin does.
        paint.color = SiteLook.ember
        c.drawArc(arc, angle - 90f, 90f, false, paint)
    }
}

// PixelField: a still grid of 2 px square dots behind the page, fading out towards the edges from the point
// (atX, atY) — the site's radial mask, ellipse 70% × 65%, solid to 30%.
class PixelField(ctx: Context, private val atX: Float = 0.5f, private val atY: Float = 0.4f) : View(ctx) {
    private val paint = Paint().apply { color = SiteLook.ink }
    private val step = SiteLook.px(ctx, 22f)
    private val dot = maxOf(1f, SiteLook.px(ctx, 2f))

    override fun onDraw(c: Canvas) {
        val cx = width * atX
        val cy = height * atY
        val rx = width * 0.7f
        val ry = height * 0.65f
        var y = 0f
        while (y < height) {
            var x = 0f
            while (x < width) {
                val dx = (x - cx) / rx
                val dy = (y - cy) / ry
                val d = Math.sqrt((dx * dx + dy * dy).toDouble()).toFloat()
                val mask = if (d <= 0.3f) 1f else (1f - (d - 0.3f) / 0.7f).coerceAtLeast(0f)
                if (mask > 0f) {
                    paint.alpha = (255 * 0.13f * mask).toInt()
                    c.drawRect(x, y, x + dot, y + dot, paint)
                }
                x += step
            }
            y += step
        }
    }
}
