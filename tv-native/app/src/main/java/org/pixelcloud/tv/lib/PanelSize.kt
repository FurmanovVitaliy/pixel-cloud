package org.pixelcloud.tv.lib

// The panel's own pixels: the display mode's, or a system property's where it says more. Android TV
// may know only a 1080p mode on a 4K panel — some TVs do (read via adb) — and the panel
// is then in sys.display-size or vendor.display-size ("3840x2160"), as ExoPlayer reads it too. The
// station picks 1440p by it.
fun panelSize(
    modeWidth: Int,
    modeHeight: Int,
    properties: List<String>,
): Pair<Int, Int> {
    var best = modeWidth to modeHeight
    for (p in properties) {
        val parts = p.trim().split('x')
        if (parts.size != 2) continue
        val w = parts[0].toIntOrNull() ?: continue
        val h = parts[1].toIntOrNull() ?: continue
        if (w <= 0 || h <= 0) continue
        if (w.toLong() * h > best.first.toLong() * best.second) best = w to h
    }
    return best
}

// The screen a game's start sends for the player's resolution (frontend play/resolution.ts): "auto"
// sends it as it is, "1080" no more than 1920x1080 in its own orientation. The session's size is set
// when it starts: a change takes the next game.
fun screenToSend(
    width: Int,
    height: Int,
    resolution: String,
): Pair<Int, Int> {
    if (resolution != "1080") return width to height
    return if (width >= height) minOf(width, 1920) to minOf(height, 1080) else minOf(width, 1080) to minOf(height, 1920)
}
