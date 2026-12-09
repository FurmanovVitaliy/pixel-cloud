package org.pixelcloud.tv.ui

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.drawable.ClipDrawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.LayerDrawable
import android.view.Gravity
import android.view.View
import android.view.animation.LinearInterpolator
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout

// ScreenshotCarousel.tsx: a 16:9 frame of the game's shots, the dots under it. The frame takes no focus — the
// dots are the page's pad tabs, so LT/RT step them from anywhere (the page passes those keys to step). It
// turns on by itself every AUTOPLAY_MS; the picked dot fills over that time.
class Screenshots(ctx: Context, private val urls: List<String>) : LinearLayout(ctx) {
    var onChange: (String) -> Unit = {}
    private var at = 0
    private val image = ImageView(ctx).apply { scaleType = ImageView.ScaleType.CENTER_CROP }

    // The shot that was on screen stays under the new one until that has faded in: no grey gap between them.
    private val under = ImageView(ctx).apply { scaleType = ImageView.ScaleType.CENTER_CROP }
    private val dots =
        LinearLayout(ctx).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER
        }
    private val radius = SiteLook.px(ctx, 16f)
    private var progress: ValueAnimator? = null
    private val next = Runnable { step(1) }
    val frame =
        FrameLayout(ctx).apply {
            clipToOutline = true
            background =
                GradientDrawable().apply {
                    setColor(SiteLook.surface)
                    cornerRadius = radius
                }
            addView(under, FrameLayout.LayoutParams(-1, -1))
            addView(image, FrameLayout.LayoutParams(-1, -1))
        }

    init {
        orientation = VERTICAL
        gravity = Gravity.CENTER_HORIZONTAL
        addView(frame, LayoutParams(-1, 0))
        if (urls.size > 1) {
            // ScreenshotCarousel.tsx: justify-center. LT, the dots and RT are one group in the
            // middle of the frame, not a row that starts at its left edge.
            val row =
                LinearLayout(ctx).apply {
                    orientation = HORIZONTAL
                    gravity = Gravity.CENTER
                    val gap = SiteLook.px(ctx, 8f).toInt()
                    addView(SiteLook.padHint(ctx, "LT"))
                    addView(
                        dots,
                        LayoutParams(-2, -2).apply {
                            leftMargin = gap
                            rightMargin = gap
                        },
                    )
                    addView(SiteLook.padHint(ctx, "RT"))
                }
            addView(
                row,
                LayoutParams(-2, -2).apply {
                    topMargin = SiteLook.px(ctx, 16f).toInt()
                    gravity = Gravity.CENTER_HORIZONTAL
                },
            )
        }
        show()
    }

    // The shot on screen, so the page can colour its wash before the next change.
    fun shownUrl(): String = urls.getOrElse(at) { "" }

    // The frame is 16:9 of the width it gets.
    override fun onMeasure(
        widthMeasureSpec: Int,
        heightMeasureSpec: Int,
    ) {
        frame.layoutParams.height = MeasureSpec.getSize(widthMeasureSpec) * 9 / 16
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        schedule()
    }

    override fun onDetachedFromWindow() {
        removeCallbacks(next)
        progress?.cancel()
        super.onDetachedFromWindow()
    }

    // step moves by d, round the ends; false when there is nothing to step through. The timer starts anew.
    fun step(d: Int): Boolean {
        if (urls.size < 2) return false
        at = (at + d + urls.size) % urls.size
        show()
        schedule()
        return true
    }

    private fun schedule() {
        removeCallbacks(next)
        if (urls.size > 1 && isAttachedToWindow) postDelayed(next, AUTOPLAY_MS)
    }

    // The new shot fades in over the old one, as the site's 900 ms cross-fade. The neighbours load meanwhile,
    // so the next step finds its shot in memory.
    private fun show() {
        val (w, shotH) = shotSize(context)
        image.animate().cancel()
        image.drawable?.let { under.setImageDrawable(it) }
        image.alpha = 0f
        ImageLoader.load(image, urls.getOrElse(at) { "" }, w, shotH) { bmp ->
            if (bmp != null) image.animate().alpha(1f).setDuration(900).setInterpolator(Motion.outExpo).start()
        }
        if (urls.size > 1) {
            ImageLoader.prefetch(urls[(at + 1) % urls.size], w, shotH)
            ImageLoader.prefetch(urls[(at - 1 + urls.size) % urls.size], w, shotH)
        }
        if (urls.isNotEmpty()) onChange(urls[at])
        dots.removeAllViews()
        progress?.cancel()
        val h = SiteLook.px(context, 5f).toInt()
        urls.indices.forEach { i ->
            val on = i == at
            dots.addView(
                View(context).apply {
                    if (on) {
                        // bg-ink/30 track, the ink fill growing over AUTOPLAY_MS (carousel-progress).
                        val fill =
                            ClipDrawable(
                                GradientDrawable().apply {
                                    cornerRadius = h.toFloat()
                                    setColor(SiteLook.ink)
                                },
                                Gravity.START,
                                ClipDrawable.HORIZONTAL,
                            )
                        background =
                            LayerDrawable(
                                arrayOf(
                                    GradientDrawable().apply {
                                        cornerRadius = h.toFloat()
                                        setColor((SiteLook.ink and 0x00FFFFFF) or 0x4D000000)
                                    },
                                    fill,
                                ),
                            )
                        progress =
                            ValueAnimator.ofInt(0, 10000).apply {
                                duration = AUTOPLAY_MS
                                interpolator = LinearInterpolator()
                                addUpdateListener { fill.level = it.animatedValue as Int }
                                start()
                            }
                    } else {
                        background =
                            GradientDrawable().apply {
                                cornerRadius = h.toFloat()
                                setColor((SiteLook.ink and 0x00FFFFFF) or 0x59000000)
                            }
                    }
                },
                LayoutParams(SiteLook.px(context, if (on) 32f else 5f).toInt(), h).apply {
                    leftMargin = SiteLook.px(context, 3f).toInt()
                    rightMargin = leftMargin
                },
            )
        }
    }

    companion object {
        const val AUTOPLAY_MS = 5000L

        // The size a shot is decoded at: the page's wash asks for the same, so it finds the shot in memory.
        fun shotSize(ctx: Context): Pair<Int, Int> {
            val w = ctx.resources.displayMetrics.widthPixels / 2
            return w to w * 9 / 16
        }
    }
}
