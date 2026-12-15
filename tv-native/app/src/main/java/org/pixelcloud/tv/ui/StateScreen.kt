package org.pixelcloud.tv.ui

import android.animation.ObjectAnimator
import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.view.Gravity
import android.view.View
import android.view.animation.LinearInterpolator
import android.widget.ImageView
import android.widget.LinearLayout
import org.pixelcloud.tv.R

// StateScreen is components/StateScreen.tsx and Spinner.tsx: one outcome alone in the middle of the space it
// is given — an icon, a title, a line of explanation and, when there is a way on, a single action.
object StateScreen {
    enum class Kind { SUCCESS, EMPTY, ERROR }

    private val L = SiteLook

    // Spinner.tsx: a ring of the line colour with its top in ember, turning, and what is awaited under it.
    fun loading(
        ctx: Context,
        label: String,
    ) = LinearLayout(ctx).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        val size = L.px(ctx, 28f).toInt()
        val ring =
            object : View(ctx) {
                val p =
                    Paint(Paint.ANTI_ALIAS_FLAG).apply {
                        style = Paint.Style.STROKE
                        strokeWidth = L.px(ctx, 2f)
                    }
                val r = RectF()

                override fun onDraw(c: Canvas) {
                    val h = p.strokeWidth / 2
                    r.set(h, h, width - h, height - h)
                    p.color = L.line
                    c.drawOval(r, p)
                    p.color = L.ember
                    c.drawArc(r, -135f, 90f, false, p)
                }
            }
        addView(ring, LinearLayout.LayoutParams(size, size))
        ObjectAnimator.ofFloat(ring, View.ROTATION, 0f, 360f).apply {
            duration = 1000
            repeatCount = ValueAnimator.INFINITE
            interpolator = LinearInterpolator()
            start()
        }
        addView(L.body(ctx, label, 14f, L.muted), LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.px(ctx, 16f).toInt() })
    }

    // action keeps its own height when it was given one (a button of SiteLook.buttonHeight).
    fun message(
        ctx: Context,
        kind: Kind,
        title: String,
        text: String,
        action: View? = null,
        actionHeight: Int = -2,
    ) = LinearLayout(ctx).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        val (icon, sizePx, color) =
            when (kind) {
                Kind.SUCCESS -> Triple(R.drawable.ic_check, 48f, L.ok)
                Kind.EMPTY -> Triple(R.drawable.ic_search, 80f, L.faint)
                Kind.ERROR -> Triple(R.drawable.ic_circle_alert, 80f, L.danger)
            }
        val size = L.px(ctx, sizePx).toInt()
        addView(
            ImageView(ctx).apply {
                setImageResource(icon)
                setColorFilter(color)
            },
            LinearLayout.LayoutParams(size, size),
        )
        val width = L.px(ctx, 380f).toInt()
        addView(
            L.body(ctx, title, 22f, weight = 700).apply {
                gravity = Gravity.CENTER
                letterSpacing = -0.01f
            },
            LinearLayout.LayoutParams(width, -2).apply { topMargin = L.px(ctx, 28f).toInt() },
        )
        addView(
            L.body(ctx, text, 15f, L.muted).apply {
                gravity = Gravity.CENTER
                setLineSpacing(0f, 1.4f)
            },
            LinearLayout.LayoutParams(width, -2).apply { topMargin = L.px(ctx, 8f).toInt() },
        )
        if (action != null) addView(action, LinearLayout.LayoutParams(-2, actionHeight).apply { topMargin = L.px(ctx, 32f).toInt() })
    }
}
