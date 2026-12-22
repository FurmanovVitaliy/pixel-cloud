package org.pixelcloud.tv.rate

// The browser's buffer, one way for every player: the page pins it
// to what the frames' spread asks within the delay's budget, and the player chooses only the frame
// rate. Until then the player chose Responsive (30 ms) or Quality (the browser's own, later 1.5
// round trips): two knobs — the buffer and a bitrate cap — that are the service's to set.
// Source: frontend/src/features/play/rate/latency.ts
//
// latencyMessage tells the station the buffer to pin: it bounds the browser's buffer with the
// playout-delay extension of the video packets, which WebKit reads though the page cannot ask it.
// Exactly that many ms, not none: libwebrtc gives frames of a zero buffer no time to be
// shown at, and WebKit shows none of them (on an iPad: 60 frames decoded, the picture
// still). "fast" is the word the station reads for a pinned buffer (station-node pkg/wrtc
// playout.go). Sent each second, so a new connection or a restarted station hears it too.
fun latencyMessage(ms: Int): String {
    return """{"type":"latency","mode":"fast","ms":$ms}"""
}

// STATION_MS is the station's share of a frame's way, estimated: capture to RTP 2-3 ms (measured
// with vah265enc) and on average half of gamescope's 8 ms composite at 120 Hz.
// Source: frontend/src/features/play/rate/sample.ts (STATION_MS) — the rate package is ported alone.
const val STATION_MS = 7

// The whole delay the buffer may take its share of, from the game to the screen: a bound
// over the internet (120 ms), and in the player's own network what it was there
// before the buffer followed the spread (~50 ms: at 70-90 ms of buffer the delay went 31 -> 86 ms
// on a home Wi-Fi). The rest of the way: the station (STATION_MS), half the
// round trip, the decoder and the display.
const val BUFFER_LEAST = 30
const val BUFFER_STEP = 10

// Over the spread only while the path loses packets: a resend needs the time of a round trip in
// the buffer (lossy, without it 8.6 -> 11.2 freezes in 5 min); on a path that loses none rounding
// the spread up to the next ten is margin enough (4g-good 105 -> 95 ms from capture to the
// screen). The spread stays the 99th percentile — the 95th left 4G's gaps of 200 ms to freeze
// (measured).
const val BUFFER_MARGIN_MS = 10
const val BUFFER_DECODE_MS = 10
const val BUFFER_DISPLAY_MS = 8
const val BUDGET_INTERNET_MS = 120
const val BUDGET_LAN_MS = 60

// bufferMs is the browser's buffer for the next second: enough to show evenly
// the frames that come late (the spread, FrameDelay) — and a margin for resends while the path
// loses packets (lossy) — within what the whole delay
// leaves of its budget, never under 30 ms (FlexFEC covers single losses; WebKit shows nothing
// at 0). On an even path it is 30; when 4G brings frames in gaps it grows at once to what the
// budget leaves (~70 ms on 4G), and back down a step a second when the gaps are 30 s gone.
// ?buffer=N in the address sets it by hand. In tens of ms.
fun bufferMs(
    search: String,
    leastRttMs: Double?,
    spreadMs: Double? = null,
    last: Int? = null,
    lan: Boolean = false,
    lossy: Boolean = false,
): Int {
    val askedRaw = queryParams(search)["buffer"]
    val asked =
        if (askedRaw == null) {
            Double.NaN
        } else if (askedRaw.isEmpty()) {
            0.0
        } else {
            askedRaw.toDoubleOrNull() ?: Double.NaN
        }
    if (asked.isFinite() && asked >= 0) return Math.round(asked).toInt()
    val budget = if (lan) BUDGET_LAN_MS else BUDGET_INTERNET_MS
    val room = (Math.floor((budget - STATION_MS - (leastRttMs ?: 0.0) / 2 - BUFFER_DECODE_MS - BUFFER_DISPLAY_MS) / BUFFER_STEP) * BUFFER_STEP).toInt()
    val want = (Math.ceil(((spreadMs ?: 0.0) + if (lossy) BUFFER_MARGIN_MS.toDouble() else 0.0) / BUFFER_STEP) * BUFFER_STEP).toInt()
    val next = maxOf(BUFFER_LEAST, minOf(want, room))
    return if (last != null && next < last) maxOf(next, last - BUFFER_STEP) else next
}

// queryParams: the page's address as a map of its query parameters (first value wins).
private fun queryParams(search: String): Map<String, String> {
    val q = search.removePrefix("?")
    if (q.isEmpty()) return emptyMap()
    val out = LinkedHashMap<String, String>()
    for (pair in q.split("&")) {
        if (pair.isEmpty()) continue
        val i = pair.indexOf('=')
        val key = if (i == -1) pair else pair.substring(0, i)
        val value = if (i == -1) "" else pair.substring(i + 1)
        val k = java.net.URLDecoder.decode(key, Charsets.UTF_8)
        if (!out.containsKey(k)) out[k] = java.net.URLDecoder.decode(value, Charsets.UTF_8)
    }
    return out
}
