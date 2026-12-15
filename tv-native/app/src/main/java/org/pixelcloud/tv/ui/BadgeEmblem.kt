package org.pixelcloud.tv.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.view.View

// A badge's emblem, drawn like the coin (PlayerStats.tsx — BadgeEmblem): a 12×12 grid of ember
// pixels, the sign cut in the ground's colour. Not earned, the TV dims it and greys it, as the
// site's opacity-40 grayscale does.
class BadgeEmblem(ctx: Context, private val grid: List<String>, private val earned: Boolean = true) : View(ctx) {
    private val paint = Paint()

    override fun onDraw(c: Canvas) {
        if (width == 0 || height == 0) return
        val rows = grid.size
        grid.forEachIndexed { y, row ->
            val cols = row.length
            if (cols == 0) return@forEachIndexed
            row.forEachIndexed { x, cell ->
                if (cell == '.') return@forEachIndexed
                paint.color =
                    when {
                        cell == 'c' -> SiteLook.ground
                        !earned -> SiteLook.faint
                        else -> SiteLook.ember
                    }
                // Integer edges, as the site's shapeRendering="crispEdges": a fractional cell blurs.
                c.drawRect(
                    (x * width / cols).toFloat(),
                    (y * height / rows).toFloat(),
                    ((x + 1) * width / cols).toFloat(),
                    ((y + 1) * height / rows).toFloat(),
                    paint,
                )
            }
        }
    }
}
