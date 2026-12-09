package org.pixelcloud.tv.ui

import android.content.Context
import android.view.View
import android.view.ViewGroup
import android.widget.AbsListView
import android.widget.BaseAdapter
import android.widget.GridView
import org.pixelcloud.tv.lib.CurrentPlay
import org.pixelcloud.tv.lib.playState
import org.pixelcloud.tv.model.Catalog
import org.pixelcloud.tv.model.Game

// GameGrid lays the library's covers out in rows: as many columns as keep a card about 150 dp wide, the
// way two rows of covers fill the TV. A on a card calls open with the game.
class GameGrid(ctx: Context, private val open: (Game) -> Unit) : GridView(ctx) {
    private var catalog: Catalog? = null

    // The player's own session and its label (playLabel), shown on its game's card.
    private var play: CurrentPlay? = null
    private var playText: String? = null
    private val gap = SiteLook.px(ctx, 20f).toInt()

    private val adapter =
        object : BaseAdapter() {
            override fun getCount() = catalog?.games?.size ?: 0

            override fun getItem(position: Int) = catalog!!.games[position]

            override fun getItemId(position: Int) = position.toLong()

            override fun getView(
                position: Int,
                convert: View?,
                parent: ViewGroup,
            ): View {
                val card =
                    convert as? GameCard ?: GameCard(context).apply {
                        isFocusable = false
                        layoutParams = AbsListView.LayoutParams(-1, -2)
                    }
                val c = catalog!!
                val g = c.games[position]
                val own = play?.takeIf { it.gameId == g.id }
                card.bind(g, playState(g, c.mode, c.steam), if (own != null) playText else null, own?.connected ?: false)
                return card
            }
        }

    init {
        numColumns = 6
        stretchMode = STRETCH_COLUMN_WIDTH
        horizontalSpacing = gap
        verticalSpacing = gap
        // pt-5 keeps the lift inside the scroll; the page, not the grid, insets the sides.
        setPadding(0, SiteLook.px(ctx, 20f).toInt(), 0, SiteLook.px(ctx, 12f).toInt())
        clipToPadding = false
        // index.css — scroll-fade-head: the head stays solid at rest and dissolves over 40 px once the grid
        // moves, so a row sliding under the toolbar fades out instead of ending on a hard edge. The list's
        // top edge strength is how far its first row has gone up, up to that length: min(--scroll-top, 40px).
        // Without clipToPadding the edge sits on the grid's own top, where the site's mask starts.
        isVerticalFadingEdgeEnabled = true
        setFadingEdgeLength(SiteLook.px(ctx, 40f).toInt())
        // No colour hint: the fade cuts through to the dot field, as the mask does.
        cacheColorHint = 0
        selector = android.graphics.drawable.ColorDrawable(0)
        setDrawSelectorOnTop(false)
        isFocusable = true
        setAdapter(adapter)
        setOnItemClickListener { _, _, position, _ -> open(catalog!!.games[position]) }
        // Two rows have to fit the TV. More columns make the covers shorter when the width is tight
        // (the filter panel open); six is the site's wide grid when they already fit.
        // GridView keeps the focus itself and marks the chosen card selected: the card shows that as focus.
        setOnFocusChangeListener { _, has -> selectedView?.isSelected = has }
    }

    override fun onMeasure(
        widthMeasureSpec: Int,
        heightMeasureSpec: Int,
    ) {
        val w = MeasureSpec.getSize(widthMeasureSpec) - paddingLeft - paddingRight
        val h = MeasureSpec.getSize(heightMeasureSpec) - paddingTop - paddingBottom
        if (MeasureSpec.getMode(heightMeasureSpec) == MeasureSpec.EXACTLY && w > 0 && h > 0) {
            val cols = columnsThatFit(w, h)
            if (cols != numColumns) numColumns = cols
        }
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    // The foot keeps its hard edge: two rows fill the grid, and a fade there would eat the lower row's rating.
    override fun getBottomFadingEdgeStrength() = 0f

    private fun columnsThatFit(
        w: Int,
        h: Int,
    ): Int {
        var cols = 6
        while (cols < 8) {
            // gap, not horizontalSpacing: GridView reports 0 for that until its first layout, so the first
            // pass picked a column more and the covers jumped from seven columns to six as they rose in.
            val cardW = (w - gap * (cols - 1)) / cols
            if (cardW <= 0) break
            val cardH = cardW * 4 / 3
            if (cardH * 2 + gap <= h) return cols
            cols++
        }
        return cols
    }

    // show keeps the card picked: a refresh puts the focus back on the same game, wherever it moved.
    fun show(
        c: Catalog,
        play: CurrentPlay? = this.play,
        label: String? = playText,
    ) {
        val at = selectedItemPosition.takeIf { it >= 0 }?.let { catalog?.games?.getOrNull(it)?.id }
        catalog = c
        this.play = play
        playText = label
        adapter.notifyDataSetChanged()
        val i = c.games.indexOfFirst { it.id == at }
        if (i >= 0 && i != selectedItemPosition) setSelection(i)
    }
}
