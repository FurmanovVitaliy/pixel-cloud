package org.pixelcloud.tv.ui

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.LayerDrawable
import android.view.Gravity
import android.view.View
import android.widget.ImageButton
import android.widget.LinearLayout
import android.widget.ScrollView
import org.pixelcloud.tv.R
import org.pixelcloud.tv.lib.STAR_COUNTS

// FilterPanel.tsx, the TV's drawer: the full height at the left, "Sort & filter" and the close on top, the
// sections in the middle (E8-E11 fill body), Clear and "Show N games" at the foot. onSlide tells the page
// how far it is open so the cards move aside instead of sitting under it.
class FilterPanel(ctx: Context) : LinearLayout(ctx) {
    var onClose: () -> Unit = {}
    var onClear: () -> Unit = {}

    // How many pixels of the panel are on screen, so the page can move the cards over by the same amount.
    var onSlide: (Int) -> Unit = {}

    // The view the focus enters the panel on: the order picked (E8); the close until then.
    var entry: () -> View? = { null }

    val body = LinearLayout(ctx).apply { orientation = VERTICAL }
    val isOpen get() = visibility == VISIBLE && translationX == 0f

    private val close =
        ImageButton(ctx).apply {
            setImageResource(R.drawable.ic_x)
            imageTintList = ColorStateList.valueOf(SiteLook.muted)
            scaleType = android.widget.ImageView.ScaleType.CENTER_INSIDE
            val p = SiteLook.px(ctx, 10f).toInt()
            setPadding(p, p, p, p)
            isFocusable = true
            background =
                GradientDrawable().apply {
                    cornerRadius = SiteLook.px(ctx, 8f)
                    setColor(0)
                }
            setOnClickListener { onClose() }
        }
    private val clear =
        SiteLook.button(ctx, "Clear", SiteLook.Variant.OUTLINE).apply {
            isEnabled = false
            setOnClickListener { onClear() }
        }
    private val show = SiteLook.button(ctx, "Show 0 games").apply { setOnClickListener { onClose() } }

    init {
        orientation = VERTICAL
        isClickable = true
        // bg-surface with the line on the right edge (drawer:border-r).
        background =
            LayerDrawable(
                arrayOf(
                    GradientDrawable().apply { setColor(SiteLook.line) },
                    GradientDrawable().apply { setColor(SiteLook.surface) },
                ),
            ).apply { setLayerInset(1, 0, 0, maxOf(1, SiteLook.px(ctx, 1f).toInt()), 0) }
        elevation = SiteLook.dp(ctx, 16f)
        val pad = SiteLook.px(ctx, 20f).toInt()
        addView(
            LinearLayout(ctx).apply {
                orientation = HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(pad, pad, pad - SiteLook.px(ctx, 8f).toInt(), SiteLook.px(ctx, 4f).toInt())
                addView(
                    SiteLook.body(ctx, "SORT & FILTER", 13f, SiteLook.muted, 600).apply { letterSpacing = 0.06f },
                    LayoutParams(0, -2, 1f),
                )
                val s = SiteLook.px(ctx, 36f).toInt()
                addView(close, LayoutParams(s, s))
            },
        )
        addView(
            ScrollView(ctx).apply {
                isVerticalScrollBarEnabled = false
                addView(body.apply { setPadding(pad, 0, pad, pad) })
            },
            LayoutParams(-1, 0, 1f),
        )
        addView(View(ctx).apply { setBackgroundColor(SiteLook.line) }, LayoutParams(-1, maxOf(1, SiteLook.px(ctx, 1f).toInt())))
        addView(
            LinearLayout(ctx).apply {
                orientation = HORIZONTAL
                val v = SiteLook.px(ctx, 12f).toInt()
                setPadding(pad, v, pad, v)
                val h = SiteLook.buttonHeight(ctx, SiteLook.Variant.QUIET)
                addView(clear, LayoutParams(-2, h))
                addView(show, LayoutParams(0, h, 1f).apply { leftMargin = SiteLook.px(ctx, 12f).toInt() })
            },
        )
        visibility = GONE
    }

    // shown is the count the grid shows with the filters; active whether any filter is set.
    fun update(
        shown: Int,
        active: Boolean,
    ) {
        show.text = "SHOW $shown ${if (shown == 1) "GAME" else "GAMES"}"
        clear.isEnabled = active
    }

    private val sortRows = LinearLayout(context).apply { orientation = VERTICAL }

    private val genreRows = LinearLayout(context).apply { orientation = VERTICAL }
    private val genreSection by lazy { section("Categories", genreRows) }
    private var allGenres = false

    // Categories: a box per genre of the games, the first FIRST_GENRES until "Show all"; A toggles one.
    fun setGenres(
        genres: List<String>,
        picked: List<String>,
        toggle: (String) -> Unit,
    ) {
        if (genreSection.parent == null) body.addView(genreSection, minOf(1, body.childCount))
        val at = genreRows.indexOfChild(genreRows.focusedChild)
        genreRows.removeAllViews()
        if (genres.isEmpty()) {
            genreRows.addView(SiteLook.body(context, "The games have no genres yet.", 13f, SiteLook.faint))
            return
        }
        val first = if (allGenres) genres else genres.take(FIRST_GENRES)
        val hiddenPicked = if (allGenres) emptyList() else picked.filter { it !in first }
        for (g in first + hiddenPicked) genreRows.addView(checkRow(g, g in picked) { toggle(g) })
        if (genres.size > FIRST_GENRES) {
            genreRows.addView(
                SiteLook.button(context, if (allGenres) "Show fewer" else "Show all ${genres.size}", SiteLook.Variant.GHOST).apply {
                    isAllCaps = false
                    text = if (allGenres) "Show fewer" else "Show all ${genres.size}"
                    setOnClickListener {
                        allGenres = !allGenres
                        setGenres(genres, picked, toggle)
                    }
                },
                LayoutParams(-2, SiteLook.buttonHeight(context, SiteLook.Variant.QUIET)),
            )
        }
        if (at >= 0) genreRows.getChildAt(minOf(at, genreRows.childCount - 1))?.requestFocus()
    }

    private val starRows = LinearLayout(context).apply { orientation = VERTICAL }
    private val starSection by lazy { section("Rating", starRows) }

    // Rating: a box per star count of STAR_COUNTS with its five stars and how many games have it; a count
    // no game has is off unless picked.
    fun setStars(
        counts: List<Int>,
        picked: List<Int>,
        toggle: (Int) -> Unit,
    ) {
        if (starSection.parent == null) body.addView(starSection, minOf(2, body.childCount))
        val at = starRows.indexOfChild(starRows.focusedChild)
        starRows.removeAllViews()
        STAR_COUNTS.forEachIndexed { i, n ->
            val row = checkRow("", n in picked, enabled = counts[i] > 0 || n in picked) { toggle(n) }
            row.removeViewAt(1)
            row.contentDescription = "$n of 5 stars"
            val size = SiteLook.px(context, 14f).toInt()
            for (s in 1..5) row.addView(
                android.widget.ImageView(context).apply {
                    setImageResource(R.drawable.ic_star)
                    imageTintList = ColorStateList.valueOf(if (s <= n) SiteLook.ember else (SiteLook.faint and 0x00FFFFFF) or 0x59000000)
                },
                LayoutParams(size, size).apply { rightMargin = SiteLook.px(context, 4f).toInt() },
            )
            row.addView(
                SiteLook.body(context, "(${counts[i]})", 14f, SiteLook.muted),
                LayoutParams(-2, -2).apply {
                    leftMargin = SiteLook.px(context, 4f).toInt()
                },
            )
            starRows.addView(row)
        }
        if (at >= 0) starRows.getChildAt(at)?.requestFocus()
    }

    private val yearRow =
        LinearLayout(context).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
    private val yearSection by lazy { section("Year", yearRow) }

    // Year: From and To over the games' years, Any first; the site's selects step round on A here, the
    // From never after the To.
    fun setYears(
        years: List<Int>,
        from: Int?,
        to: Int?,
        pick: (Int?, Int?) -> Unit,
    ) {
        if (yearSection.parent == null) body.addView(yearSection, minOf(3, body.childCount))
        val at = yearRow.indexOfChild(yearRow.focusedChild)
        yearRow.removeAllViews()
        if (years.isEmpty()) {
            yearRow.addView(SiteLook.body(context, "The games have no release years yet.", 13f, SiteLook.faint))
            return
        }

        fun next(
            options: List<Int?>,
            v: Int?,
        ) = options[(options.indexOf(v) + 1) % options.size]
        val asc = years.sorted()
        val fromOptions = listOf<Int?>(null) + asc.filter { to == null || it <= to }
        val toOptions = listOf<Int?>(null) + asc.filter { from == null || it >= from }
        val h = SiteLook.buttonHeight(context, SiteLook.Variant.QUIET)

        fun select(
            prefix: String,
            v: Int?,
            onA: () -> Unit,
        ) = SiteLook.button(context, "", SiteLook.Variant.QUIET).apply {
            isAllCaps = false
            text = "$prefix ${v ?: "Any"}"
            setOnClickListener { onA() }
        }
        yearRow.addView(select("From", from) { pick(next(fromOptions, from), to) }, LayoutParams(0, h, 1f))
        yearRow.addView(
            SiteLook.body(context, "–", 14f, SiteLook.faint),
            LayoutParams(-2, -2).apply {
                leftMargin = SiteLook.px(context, 8f).toInt()
                rightMargin = leftMargin
            },
        )
        yearRow.addView(select("To", to) { pick(from, next(toOptions, to)) }, LayoutParams(0, h, 1f))
        if (at >= 0) yearRow.getChildAt(at)?.requestFocus()
    }

    // Sort by: the radio rows of the orders; A picks one.
    fun setSort(
        options: List<Pair<String, String>>,
        value: String,
        pick: (String) -> Unit,
    ) {
        if (sortRows.parent == null) body.addView(section("Sort by", sortRows), 0)
        val at = sortRows.indexOfChild(sortRows.focusedChild)
        sortRows.removeAllViews()
        for ((key, label) in options) {
            sortRows.addView(checkRow(label, key == value, radio = true) { pick(key) })
        }
        if (at >= 0) sortRows.getChildAt(at)?.requestFocus()
        entry = { (0 until sortRows.childCount).map { sortRows.getChildAt(it) }.firstOrNull { it.isActivated } }
    }

    // A fieldset of the panel: the legend over its rows, 24 px between sections.
    fun section(
        legend: String,
        rows: View,
    ) = LinearLayout(context).apply {
        orientation = VERTICAL
        setPadding(0, SiteLook.px(context, 8f).toInt(), 0, SiteLook.px(context, 16f).toInt())
        addView(
            SiteLook.body(context, legend, 15f, SiteLook.ink, 600),
            LayoutParams(-1, -2).apply {
                bottomMargin = SiteLook.px(context, 8f).toInt()
            },
        )
        addView(rows)
    }

    // CheckRow: a square box (round for a radio) ahead of the label, the whole row is the target; on is
    // the row's activated state.
    fun checkRow(
        label: CharSequence,
        on: Boolean,
        radio: Boolean = false,
        enabled: Boolean = true,
        toggle: () -> Unit,
    ) = LinearLayout(context).apply {
        orientation = HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        isFocusable = true
        isClickable = true
        isEnabled = enabled
        isActivated = on
        alpha = if (enabled) 1f else 0.4f
        minimumHeight = SiteLook.px(context, 44f).toInt()
        val p = SiteLook.px(context, 8f).toInt()
        setPadding(p, 0, p, 0)
        background =
            GradientDrawable().apply {
                cornerRadius = SiteLook.px(context, 8f)
                setColor(0)
            }
        val box = SiteLook.px(context, 16f).toInt()
        addView(
            object : View(context) {
                val paint = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG)

                override fun onDraw(c: android.graphics.Canvas) {
                    val w = width.toFloat()
                    val r = if (radio) w / 2 else SiteLook.px(context, 4f)
                    paint.style = android.graphics.Paint.Style.FILL
                    paint.color = if (on) SiteLook.ember else SiteLook.raised
                    c.drawRoundRect(0f, 0f, w, w, r, r, paint)
                    if (!on) {
                        paint.style = android.graphics.Paint.Style.STROKE
                        paint.strokeWidth = 1f
                        paint.color = SiteLook.line
                        c.drawRoundRect(0.5f, 0.5f, w - 0.5f, w - 0.5f, r, r, paint)
                    } else if (radio) {
                        paint.color = SiteLook.ground
                        c.drawCircle(w / 2, w / 2, w * 0.19f, paint)
                    } else {
                        paint.color = SiteLook.ground
                        paint.style = android.graphics.Paint.Style.STROKE
                        paint.strokeWidth = w * 0.14f
                        paint.strokeCap = android.graphics.Paint.Cap.ROUND
                        val path =
                            android.graphics.Path().apply {
                                moveTo(w * 0.27f, w * 0.52f)
                                lineTo(w * 0.43f, w * 0.68f)
                                lineTo(w * 0.74f, w * 0.34f)
                            }
                        c.drawPath(path, paint)
                    }
                }
            },
            LayoutParams(box, box).apply { rightMargin = SiteLook.px(context, 10f).toInt() },
        )
        if (label is String) addView(SiteLook.body(context, label, 14f, (SiteLook.ink and 0x00FFFFFF) or 0xE6000000.toInt()))
        setOnClickListener { if (isEnabled) toggle() }
    }

    // The focus enters once the panel has slid in: a ring following a moving row shakes (LibraryPage.tsx).
    // onSlide reports how much is showing so the cards move with the panel instead of sitting under it.
    fun open() {
        if (visibility == VISIBLE) return
        val w = width.toFloat().takeIf { it > 0f } ?: layoutParams.width.toFloat()
        translationX = -w
        visibility = VISIBLE
        animate().translationX(0f).setDuration(IN_MS).setInterpolator(Motion.outExpo)
            .setUpdateListener { onSlide((w + translationX).toInt().coerceIn(0, w.toInt())) }
            .withEndAction {
                onSlide(w.toInt())
                (entry() ?: close).requestFocus()
            }
            .start()
    }

    fun hide(done: () -> Unit = {}) {
        if (visibility != VISIBLE) return
        val w = width.toFloat().takeIf { it > 0f } ?: layoutParams.width.toFloat()
        animate().translationX(-w).setDuration(IN_MS).setInterpolator(Motion.outExpo)
            .setUpdateListener { onSlide((w + translationX).toInt().coerceIn(0, w.toInt())) }
            .withEndAction {
                visibility = GONE
                onSlide(0)
                done()
            }
            .start()
    }

    // Whether the focus, moved right from v, would leave the panel: the right edge closes it.
    fun atRightEdge(v: View): Boolean {
        val next = v.focusSearch(View.FOCUS_RIGHT) ?: return true
        var p: Any? = next.parent
        while (p is View) {
            if (p === this) return false
            p = p.parent
        }
        return true
    }

    companion object {
        const val IN_MS = 320L
        const val FIRST_GENRES = 12
    }
}
