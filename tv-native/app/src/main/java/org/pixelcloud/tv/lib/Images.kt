package org.pixelcloud.tv.lib

// IGDB returns protocol-relative image URLs (api/games.ts — absoluteUrl).
fun absoluteUrl(url: String) = if (url.startsWith("//")) "https:$url" else url

// IGDB image URLs name their size; t_screenshot_huge is 1280×720 (GamePage.tsx — sized).
fun sized(
    url: String,
    size: String,
) = absoluteUrl(url).replaceFirst(Regex("/t_[a-z0-9_]+/"), "/t_$size/")

// sampleSize is the power of two a picture is decoded down by, so it stays at least the asked size
// (BitmapFactory.Options.inSampleSize).
fun sampleSize(
    w: Int,
    h: Int,
    reqW: Int,
    reqH: Int,
): Int {
    var n = 1
    while (w / (n * 2) >= reqW && h / (n * 2) >= reqH) n *= 2
    return n
}
