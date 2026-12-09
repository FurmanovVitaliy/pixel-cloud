package org.pixelcloud.tv.ui

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PorterDuff
import android.graphics.PorterDuffXfermode
import android.graphics.RadialGradient
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.Shader
import android.view.View

// GamePage.tsx's banner. The last screenshot is sharp through the middle and gone at the left, the
// right and the foot (and it fades in from the top), so the dot field under it shows through. A
// GradientDrawable cannot fade alpha on this TV, so the mask is drawn once into a bitmap.
class FadedBanner(ctx: Context) : View(ctx) {
    private var source: Bitmap? = null
    private var masked: Bitmap? = null
    private val bitmapPaint = Paint(Paint.FILTER_BITMAP_FLAG)
    private val scrimPaint = Paint()
    private val maskPaint = Paint().apply { xfermode = PorterDuffXfermode(PorterDuff.Mode.DST_IN) }
    private val clip = Path()

    init {
        isFocusable = false
        isClickable = false
    }

    fun setImage(bmp: Bitmap) {
        source = bmp
        rebuild()
        invalidate()
    }

    override fun onSizeChanged(
        w: Int,
        h: Int,
        oldW: Int,
        oldH: Int,
    ) {
        rebuild()
    }

    override fun onDetachedFromWindow() {
        masked?.recycle()
        masked = null
        super.onDetachedFromWindow()
    }

    override fun onDraw(c: Canvas) {
        masked?.let { c.drawBitmap(it, 0f, 0f, null) }
    }

    // The box is the site's: 16 px down, 78% of the page tall. Masks are the site's two gradients,
    // intersected; the left shade sits inside them so it fades away with the picture.
    private fun rebuild() {
        val bmp = source ?: return
        if (width <= 0 || height <= 0 || bmp.isRecycled) return
        val top = SiteLook.px(context, 16f)
        val bottom = minOf(top + height * 0.78f, height.toFloat())
        val dst = RectF(0f, top, width.toFloat(), bottom)
        if (dst.height() < 2f) return
        val out = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        val c = Canvas(out)
        val radius = SiteLook.px(context, 18f)
        clip.rewind()
        clip.addRoundRect(dst, floatArrayOf(radius, radius, radius, radius, 0f, 0f, 0f, 0f), Path.Direction.CW)
        val layer = c.saveLayer(0f, 0f, width.toFloat(), height.toFloat(), null)
        c.save()
        c.clipPath(clip)
        c.drawBitmap(bmp, crop(bmp, dst), Rect(dst.left.toInt(), dst.top.toInt(), dst.right.toInt(), dst.bottom.toInt()), bitmapPaint)
        scrimPaint.shader =
            LinearGradient(
                dst.left, 0f, dst.right, 0f,
                intArrayOf(ground(230), ground(140), ground(64)),
                floatArrayOf(0f, 0.4f, 1f),
                Shader.TileMode.CLAMP,
            )
        c.drawRect(dst, scrimPaint)
        c.restore()
        maskPaint.shader =
            LinearGradient(
                0f, dst.top, 0f, dst.bottom,
                intArrayOf(Color.TRANSPARENT, Color.WHITE, Color.WHITE, white(140), white(38), Color.TRANSPARENT, Color.TRANSPARENT),
                floatArrayOf(0f, 0.14f, 0.50f, 0.68f, 0.84f, 0.96f, 1f),
                Shader.TileMode.CLAMP,
            )
        c.drawRect(dst, maskPaint)
        maskPaint.shader =
            LinearGradient(
                dst.left, 0f, dst.right, 0f,
                intArrayOf(Color.TRANSPARENT, Color.WHITE, Color.WHITE, Color.TRANSPARENT, Color.TRANSPARENT),
                floatArrayOf(0f, 0.12f, 0.30f, 0.90f, 1f),
                Shader.TileMode.CLAMP,
            )
        c.drawRect(dst, maskPaint)
        c.restoreToCount(layer)
        val prev = masked
        masked = out
        prev?.recycle()
        invalidate()
    }

    private fun crop(
        bmp: Bitmap,
        dst: RectF,
    ): Rect {
        val scale = maxOf(dst.width() / bmp.width, dst.height() / bmp.height)
        val sw = dst.width() / scale
        val sh = dst.height() / scale
        val left = ((bmp.width - sw) / 2f).toInt().coerceIn(0, bmp.width - 1)
        val top = ((bmp.height - sh) / 2f).toInt().coerceIn(0, bmp.height - 1)
        return Rect(left, top, (left + sw).toInt().coerceIn(left + 1, bmp.width), (top + sh).toInt().coerceIn(top + 1, bmp.height))
    }

    private fun ground(alpha: Int) = Color.argb(alpha, 0x16, 0x16, 0x16)

    private fun white(alpha: Int) = Color.argb(alpha, 255, 255, 255)
}

// The colour of the shot on screen, as a wash over the banner. The site blurs that shot; Android 11
// has no blur, so the wash is the shot's own colour, strongest beside the carousel and gone outward.
class ShotGlow(ctx: Context) : View(ctx) {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG)
    private var color = 0

    init {
        isFocusable = false
        isClickable = false
    }

    private var shift: android.animation.ValueAnimator? = null

    // The wash moves to the new shot's colour over a second, as the site's transition-opacity duration-1000.
    fun setFrom(bmp: Bitmap) {
        val to = sample(bmp)
        if (to == 0 || to == color) return
        shift?.cancel()
        if (color == 0) {
            color = to
            rebuild()
            invalidate()
            return
        }
        shift =
            android.animation.ValueAnimator.ofObject(android.animation.ArgbEvaluator(), color, to).apply {
                duration = 1000
                addUpdateListener {
                    color = it.animatedValue as Int
                    rebuild()
                    invalidate()
                }
                start()
            }
    }

    override fun onDetachedFromWindow() {
        shift?.cancel()
        super.onDetachedFromWindow()
    }

    override fun onSizeChanged(
        w: Int,
        h: Int,
        oldW: Int,
        oldH: Int,
    ) {
        rebuild()
    }

    override fun onDraw(c: Canvas) {
        if (color != 0) c.drawRect(0f, 0f, width.toFloat(), height.toFloat(), paint)
    }

    private fun rebuild() {
        if (width == 0 || height == 0 || color == 0) return
        val r = Color.red(color)
        val g = Color.green(color)
        val b = Color.blue(color)
        paint.shader =
            RadialGradient(
                width * 0.68f, height * 0.46f, width * 0.72f,
                intArrayOf(Color.argb(150, r, g, b), Color.argb(48, r, g, b), Color.TRANSPARENT),
                floatArrayOf(0f, 0.42f, 1f),
                Shader.TileMode.CLAMP,
            )
    }

    // saturate-150, held in a range that reads as light rather than a flat fill.
    private fun sample(bmp: Bitmap): Int {
        if (bmp.isRecycled || bmp.width == 0 || bmp.height == 0) return 0
        var r = 0L
        var g = 0L
        var b = 0L
        var n = 0
        val sx = maxOf(1, bmp.width / 6)
        val sy = maxOf(1, bmp.height / 6)
        var y = 0
        while (y < bmp.height) {
            var x = 0
            while (x < bmp.width) {
                val p = bmp.getPixel(x, y)
                r += Color.red(p)
                g += Color.green(p)
                b += Color.blue(p)
                n++
                x += sx
            }
            y += sy
        }
        if (n == 0) return 0
        val hsv = FloatArray(3)
        Color.RGBToHSV((r / n).toInt(), (g / n).toInt(), (b / n).toInt(), hsv)
        hsv[1] = (hsv[1] * 1.5f).coerceAtMost(1f)
        hsv[2] = hsv[2].coerceIn(0.22f, 0.62f)
        return Color.HSVToColor(hsv)
    }
}
