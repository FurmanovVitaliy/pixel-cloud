package org.pixelcloud.tv.ui

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.ColorMatrix
import android.graphics.ColorMatrixColorFilter
import android.graphics.drawable.GradientDrawable
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import org.pixelcloud.tv.R
import org.pixelcloud.tv.lib.PlayState
import org.pixelcloud.tv.lib.ageTag
import org.pixelcloud.tv.lib.sized
import org.pixelcloud.tv.model.Game
import java.util.Locale

// GameCard.tsx: the cover is the whole card, the words lie on its foot over a dense shade — name, studio,
// the age and up to two genres in frames, the rating. The player's own session sits top left, the lock of a
// game Steam does not own top right. Focus puts the ember ring round it and lifts it.
class GameCard(ctx: Context) : FrameLayout(ctx) {
    private val radius = SiteLook.px(ctx, 14f)
    private val poster = ImageView(ctx).apply { scaleType = ImageView.ScaleType.CENTER_CROP }
    private val noPoster =
        ImageView(ctx).apply {
            setImageResource(R.drawable.ic_image_off)
            imageTintList = ColorStateList.valueOf(SiteLook.faint)
        }
    private val play = LinearLayout(ctx)
    private val playDot = View(ctx)
    private val playText = small(ctx, SiteLook.ink)
    private val lock = small(ctx, (SiteLook.ink and 0x00FFFFFF) or 0xD9000000.toInt())
    private val name =
        SiteLook.body(ctx, "", 14f, Color.WHITE, 700).apply {
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
        }
    private val developer =
        SiteLook.body(ctx, "", 12f, (SiteLook.ink and 0x00FFFFFF) or 0xB3000000.toInt()).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
    private val tags = LinearLayout(ctx)
    private val rating = SiteLook.body(ctx, "", 13f, SiteLook.ink, 600)
    private val star =
        ImageView(ctx).apply {
            setImageResource(R.drawable.ic_star)
            imageTintList = ColorStateList.valueOf(SiteLook.ember)
        }
    private val ratingRow =
        LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            val s = SiteLook.px(ctx, 14f).toInt()
            minimumHeight = SiteLook.px(ctx, 19.5f).toInt()
            addView(star, LinearLayout.LayoutParams(s, s))
            addView(rating, LinearLayout.LayoutParams(-2, -2).apply { leftMargin = SiteLook.px(ctx, 6f).toInt() })
        }

    init {
        isFocusable = true
        clipToOutline = true
        background =
            GradientDrawable().apply {
                setColor(SiteLook.raised)
                cornerRadius = radius
            }
        // The site's ring-white/8 stays; the ember ring is the page's FocusRing, flush to the cover.
        tag = RING_FLUSH
        foreground = ring(0x14FFFFFF, 1f)
        addView(poster, LayoutParams(-1, -1))
        val icon = SiteLook.px(ctx, 32f).toInt()
        addView(noPoster, LayoutParams(icon, icon, Gravity.CENTER))
        addView(
            View(ctx).apply {
                background =
                    GradientDrawable(
                        GradientDrawable.Orientation.BOTTOM_TOP,
                        intArrayOf(0xFA0E0E0E.toInt(), 0xEB0E0E0E.toInt(), 0x990E0E0E.toInt(), 0x000E0E0E),
                    )
            },
            LayoutParams(-1, 0, Gravity.BOTTOM),
        )

        val inset = SiteLook.px(ctx, 10f).toInt()
        play.apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            background = chipBox(0xE6161616.toInt())
            // GameCard.tsx: px-2 py-1 around the dot and the words. small() pads the text itself,
            // which left the dot on the plaque's edge and a gap before "Paused here".
            val h = SiteLook.px(ctx, 8f).toInt()
            val v = SiteLook.px(ctx, 4f).toInt()
            setPadding(h, v, h, v)
            val dot = SiteLook.px(ctx, 6f).toInt()
            addView(playDot, LinearLayout.LayoutParams(dot, dot).apply { rightMargin = SiteLook.px(ctx, 6f).toInt() })
            playText.setPadding(0, 0, 0, 0)
            playText.includeFontPadding = false
            addView(playText)
        }
        addView(play, LayoutParams(-2, -2, Gravity.TOP or Gravity.START).apply { setMargins(inset, inset, inset, 0) })
        lock.apply {
            text = "Not owned"
            background = chipBox(0xD9161616.toInt())
            setCompoundDrawablesRelative(SiteLook.icon(context, R.drawable.ic_lock, 12f), null, null, null)
            compoundDrawablePadding = SiteLook.px(ctx, 4f).toInt()
            compoundDrawableTintList = textColors
        }
        addView(lock, LayoutParams(-2, -2, Gravity.TOP or Gravity.END).apply { setMargins(0, inset, inset, 0) })

        val foot =
            LinearLayout(ctx).apply {
                orientation = LinearLayout.VERTICAL
                val p = SiteLook.px(ctx, 12f).toInt()
                setPadding(p, p, p, p)
                addView(name)
                addView(developer, LinearLayout.LayoutParams(-1, -2).apply { topMargin = SiteLook.px(ctx, 2f).toInt() })
                tags.orientation = LinearLayout.HORIZONTAL
                addView(
                    tags,
                    LinearLayout.LayoutParams(-1, SiteLook.px(ctx, 22f).toInt()).apply { topMargin = SiteLook.px(ctx, 8f).toInt() },
                )
                addView(ratingRow, LinearLayout.LayoutParams(-2, -2).apply { topMargin = SiteLook.px(ctx, 8f).toInt() })
            }
        addView(foot, LayoutParams(-1, -2, Gravity.BOTTOM))

        setOnFocusChangeListener { _, has -> lift(has) }
    }

    // In a GridView the card is selected, not focused: the same ring and lift.
    override fun setSelected(selected: Boolean) {
        if (selected != isSelected) lift(selected)
        super.setSelected(selected)
    }

    private fun lift(on: Boolean) {
        animate().translationY(if (on) -SiteLook.px(context, 4f) else 0f).setDuration(300).start()
    }

    // The shade's height is 68% of the card; the card is 3:4.
    override fun onMeasure(
        widthMeasureSpec: Int,
        heightMeasureSpec: Int,
    ) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = w * 4 / 3
        getChildAt(2).layoutParams.height = h * 68 / 100
        super.onMeasure(MeasureSpec.makeMeasureSpec(w, MeasureSpec.EXACTLY), MeasureSpec.makeMeasureSpec(h, MeasureSpec.EXACTLY))
    }

    // label/connected: the player's own session of this game (playLabel, C8), null when none.
    fun bind(
        game: Game,
        state: PlayState = PlayState.OPEN,
        label: String? = null,
        connected: Boolean = false,
    ) {
        val locked = state == PlayState.NOT_OWNED
        poster.alpha = if (locked) 0.6f else 1f
        poster.colorFilter = if (locked) ColorMatrixColorFilter(ColorMatrix().apply { setSaturation(0f) }) else null
        noPoster.visibility = if (game.posterUrl.isEmpty()) VISIBLE else GONE
        poster.visibility = VISIBLE
        val w = resources.displayMetrics.widthPixels / 5
        ImageLoader.load(poster, if (game.posterUrl.isEmpty()) "" else sized(game.posterUrl, "cover_big"), w, w * 4 / 3) { bmp ->
            if (bmp == null && game.posterUrl.isNotEmpty()) noPoster.visibility = VISIBLE
        }

        play.visibility = if (label != null) VISIBLE else GONE
        playText.text = label ?: ""
        playDot.background =
            GradientDrawable().apply {
                shape = GradientDrawable.OVAL
                setColor(if (connected) SiteLook.ok else SiteLook.ember)
            }
        lock.visibility = if (locked) VISIBLE else GONE

        name.text = game.name
        developer.text = game.developer
        developer.visibility = if (game.developer.isEmpty()) GONE else VISIBLE
        tags.removeAllViews()
        val list = listOfNotNull(ageTag(game)) + game.genres.take(2)
        tags.visibility = if (list.isEmpty()) GONE else VISIBLE
        list.forEachIndexed { i, t ->
            tags.addView(tag(t), LinearLayout.LayoutParams(-2, -1).apply { if (i > 0) leftMargin = SiteLook.px(context, 6f).toInt() })
        }
        // A game without a rating keeps the line empty, so the names of a row stand level.
        val rated = game.rating > 0
        rating.text = if (rated) String.format(Locale.US, "%.1f", game.rating / 10) else ""
        star.visibility = if (rated) VISIBLE else INVISIBLE
    }

    private fun tag(text: String) =
        small(context, (SiteLook.ink and 0x00FFFFFF) or 0xE6000000.toInt()).apply {
            this.text = text
            gravity = Gravity.CENTER_VERTICAL
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
            setPadding(SiteLook.px(context, 6f).toInt(), 0, SiteLook.px(context, 6f).toInt(), 0)
            background =
                GradientDrawable().apply {
                    cornerRadius = SiteLook.px(context, 4f)
                    setStroke(maxOf(1, SiteLook.px(context, 1f).toInt()), (SiteLook.ink and 0x00FFFFFF) or 0x73000000)
                }
        }

    private fun chipBox(fill: Int) =
        GradientDrawable().apply {
            setColor(fill)
            cornerRadius = SiteLook.px(context, 4f)
        }

    private fun ring(
        color: Int,
        widthPx: Float,
    ) = GradientDrawable().apply {
        setColor(Color.TRANSPARENT)
        cornerRadius = radius
        setStroke(maxOf(1, SiteLook.px(context, widthPx).toInt()), color)
    }

    private companion object {
        fun small(
            ctx: Context,
            color: Int,
        ) = SiteLook.body(ctx, "", 11f, color, 600).apply {
            val v = SiteLook.px(ctx, 4f).toInt()
            val h = SiteLook.px(ctx, 8f).toInt()
            setPadding(h, v, h, v)
        }
    }
}
