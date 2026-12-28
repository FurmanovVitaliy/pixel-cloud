package org.pixelcloud.tv.lib

// The site's TV pages are 1680 CSS px wide (frontend/src/shared/lib/tvApp.ts — TV_WIDTH). A size of the site
// fills the window. On a TV (1920 px, density 2) this is 960/1680, the old fixed scale.
const val SITE_WIDTH = 1680f

fun siteScale(
    widthPx: Int,
    density: Float,
): Float {
    if (widthPx <= 0 || density <= 0f) return 960f / SITE_WIDTH
    return widthPx / density / SITE_WIDTH
}
