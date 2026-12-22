package org.pixelcloud.tv.rate

import kotlin.math.abs
import kotlin.math.floor
import kotlin.math.min
import kotlin.math.roundToLong

// frontend/src/features/play/rate/frames.ts's FrameDelay on the TV: the queue on the path from how late
// the frames come — a frame's one-way delay, up to a constant, is when it came less its RTP time.
object QUEUE {
    const val baseMs = 10_000.0
    const val recentMs = 500.0
    const val rtpPerMs = 90.0
    const val jumpMs = 1_000.0
    const val spreadMs = 30_000.0
    const val spreadShare = 0.99
    const val spreadFrames = 60
}

private fun round(ms: Double) = (ms * 10).roundToLong() / 10.0

// A window's least, kept as the values come.
private class LeastOf(private val windowMs: Double) {
    private val kept = ArrayDeque<Pair<Double, Double>>()

    fun add(
        t: Double,
        v: Double,
    ) {
        while (kept.isNotEmpty() && kept.last().second >= v) kept.removeLast()
        kept.addLast(t to v)
        drop(t)
    }

    fun drop(now: Double) {
        while (kept.isNotEmpty() && kept.first().first < now - windowMs) kept.removeFirst()
    }

    fun least(): Double? = kept.firstOrNull()?.second

    fun clear() = kept.clear()
}

class FrameDelay {
    private val base = LeastOf(QUEUE.baseMs)
    private val recent = LeastOf(QUEUE.recentMs)
    private var lastRtp = 0L
    private var lastDelay = 0.0
    private var hasLast = false
    private var rtpMs = 0.0
    private var since: Double? = null
    private val spread = ArrayDeque<Pair<Double, Double>>()

    // add takes a frame: when it came (ms, a monotonic clock) and its 32-bit RTP timestamp.
    @Synchronized fun add(
        received: Double,
        rtp: Long,
    ) {
        if (hasLast) rtpMs += ((rtp - lastRtp).toInt()) / QUEUE.rtpPerMs // 32-bit, wrapping
        val delay = received - rtpMs
        if (hasLast && abs(delay - lastDelay) > QUEUE.jumpMs) {
            base.clear()
            recent.clear()
            spread.clear()
            since = null
        }
        if (since == null) since = received
        base.add(received, delay)
        recent.add(received, delay)
        spread.addLast(received to delay - (recent.least() ?: delay))
        while (spread.first().first < received - QUEUE.spreadMs) spread.removeFirst()
        lastRtp = rtp
        lastDelay = delay
        hasLast = true
    }

    @Synchronized fun spreadMs(): Double? {
        if (spread.size < QUEUE.spreadFrames) return null
        val sorted = spread.map { it.second }.sorted()
        return round(sorted[min(sorted.size - 1, floor(QUEUE.spreadShare * sorted.size).toInt())])
    }

    @Synchronized fun queueMs(now: Double): Double? {
        val s = since ?: return null
        if (now - s < QUEUE.recentMs) return null
        recent.drop(now)
        val r = recent.least() ?: return null
        val b = base.least() ?: return null
        return round(r - b)
    }
}
