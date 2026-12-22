package org.pixelcloud.tv.rate

import org.json.JSONObject
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.floor
import kotlin.math.max
import kotlin.math.min

// frontend/src/features/play/rate/bitrate.ts on the TV, one to one; the reasons behind each number are
// in that file's comments, kept there, not copied.

enum class ConnectionPath { LAN, DIRECT, RELAY }

// StreamSample is sample.ts's: what the client saw of the stream over the last second.
data class StreamSample(
    val kbps: Int = 0,
    val lostNow: Int = 0,
    val receivedNow: Int = 0,
    val decodedNow: Int? = null,
    val jitterMs: Double? = null,
    val decodeMs: Double? = null,
    val rttMs: Double? = null,
)

// streamDelay: the way there, the client's buffer and the decoder.
fun streamDelay(s: StreamSample): Double? {
    val jitter = s.jitterMs ?: return null
    return (s.rttMs ?: 0.0) / 2 + jitter + (s.decodeMs ?: 0.0)
}

object BITRATE {
    const val most = 25_000
    const val least = 1_000
    const val step = 250
    const val lanStart = 10_000
    const val directStart = 6_000
    const val relayStart = 6_000
    const val relayMost = 18_000
    const val stationLeast = 3_000
    const val queueMs = 30.0
    const val deepQueueMs = 100.0
    const val lossShare = 0.02
    const val lossQueueMs = 15.0
    const val heavyLossShare = 0.05
    const val queueRtts = 3.0
    const val rttRiseMs = 150.0
    const val rttDriftMs = 0.5
    const val down = 0.9
    const val midQueueMs = 60.0
    const val midDown = 0.8
    const val deepDown = 0.7
    const val blindDown = 0.85
    const val drainMs = 2000.0
    const val drainLeast = 0.3
    const val stallShare = 0.1
    const val restSeconds = 2
    const val fallShare = 0.6
    const val farUp = 1.15
    const val farSeconds = 2
    const val nearShare = 0.95
    const val nearUp = 1.05
    const val nearSeconds = 4
    const val sameShare = 0.1
    const val mostNearSeconds = 60
    const val fallSeconds = 5
    const val fallWindowSeconds = 120
    const val cautiousSeconds = 60
    const val reconnectMemoryMs = 120_000L
    const val overSmoothing = 0.1
    const val overMost = 1.35
}

data class BitrateState(
    val target: Int,
    val most: Int,
    val lan: Boolean = false,
    val estimate: Double? = null,
    val calm: Int = 0,
    val rest: Int = 0,
    val nearWait: Int? = null,
    val leastRtt: Double? = null,
    val over: Double? = null,
    val lastKbps: Int? = null,
    val sinceCut: Int? = null,
    val sinceFall: Int? = null,
    val cautious: Int? = null,
)

fun startBitrate(
    path: ConnectionPath,
    last: Int? = null,
): BitrateState {
    val state =
        when (path) {
            ConnectionPath.RELAY -> BitrateState(BITRATE.relayStart, BITRATE.relayMost)
            ConnectionPath.LAN -> BitrateState(BITRATE.lanStart, BITRATE.most, lan = true)
            ConnectionPath.DIRECT -> BitrateState(BITRATE.directStart, BITRATE.most)
        }
    if (last == null) return state
    return state.copy(target = min(state.target, stepped(state, last.toDouble(), ::floor)))
}

private fun stepped(
    state: BitrateState,
    kbps: Double,
    round: (Double) -> Double,
): Int = min(state.most, max(BITRATE.least, (round(kbps / BITRATE.step) * BITRATE.step).toInt()))

private enum class Fill { FILL, DEEP }

private fun filling(
    state: BitrateState,
    s: StreamSample,
    queueMs: Double?,
): Fill? {
    val sent = s.lostNow + s.receivedNow
    val lossy = s.lostNow > sent * BITRATE.lossShare
    if (s.lostNow > sent * BITRATE.heavyLossShare) return Fill.DEEP
    if (queueMs != null) {
        if (queueMs >= BITRATE.deepQueueMs) return Fill.DEEP
        if (queueMs >= BITRATE.queueMs || (lossy && queueMs >= BITRATE.lossQueueMs)) return Fill.FILL
        return null
    }
    val rtt = s.rttMs
    val least = state.leastRtt
    if (state.lan || rtt == null || least == null) return if (lossy) Fill.FILL else null
    return if (rtt > max(least * BITRATE.queueRtts, least + BITRATE.rttRiseMs) || lossy) Fill.FILL else null
}

private fun downShare(
    queueMs: Double?,
    deep: Boolean,
): Double {
    if (deep && queueMs != null && queueMs >= BITRATE.deepQueueMs) {
        return min(BITRATE.deepDown, max(BITRATE.drainLeast, 1 - queueMs / BITRATE.drainMs))
    }
    if (deep) return BITRATE.deepDown
    if (queueMs == null) return BITRATE.blindDown
    return if (queueMs >= BITRATE.midQueueMs) BITRATE.midDown else BITRATE.down
}

private fun cutAt(
    state: BitrateState,
    came: Double,
    share: Double,
    deep: Boolean,
): BitrateState {
    val target = min(state.target, stepped(state, (came / (state.over ?: 1.0)) * share, ::floor))
    val since = state.sinceFall
    val again = deep && since != null && since >= BITRATE.fallSeconds && since < BITRATE.fallWindowSeconds
    val fallen =
        state.copy(
            sinceCut = 0,
            sinceFall = if (deep) 0 else since,
            cautious = if (again) BITRATE.cautiousSeconds else state.cautious,
        )
    if (state.sinceCut != null && state.sinceCut < BITRATE.fallSeconds) {
        val estimate = max(state.estimate ?: came, came)
        return fallen.copy(
            target = target,
            estimate = estimate,
            nearWait = state.nearWait ?: BITRATE.nearSeconds,
            calm = 0,
            rest = BITRATE.restSeconds,
        )
    }
    val same =
        state.target > BITRATE.least && state.estimate != null &&
            abs(came - state.estimate) <= state.estimate * BITRATE.sameShare
    val nearWait = if (same) min(BITRATE.mostNearSeconds, (state.nearWait ?: BITRATE.nearSeconds) * 2) else BITRATE.nearSeconds
    return fallen.copy(target = target, estimate = came, nearWait = nearWait, calm = 0, rest = BITRATE.restSeconds)
}

private fun cameOf(
    state: BitrateState,
    kbps: Int,
    deep: Boolean = false,
): Double =
    if (deep) {
        kbps.toDouble()
    } else {
        min(max(kbps, state.lastKbps ?: 0).toDouble(), state.target * (state.over ?: 1.0))
    }

// atQueue cuts as soon as the frames show a queue, between the seconds; null when there is nothing to cut.
fun atQueue(
    state: BitrateState,
    queueMs: Double,
): BitrateState? {
    val last = state.lastKbps
    if (state.rest > 0 || queueMs < BITRATE.queueMs || last == null) return null
    if (last < state.target * BITRATE.stallShare) return null
    val deep = queueMs >= BITRATE.deepQueueMs
    if (!deep && last < state.target * 0.8) return null
    return cutAt(state, cameOf(state, last), downShare(queueMs, deep), deep)
}

// nextBitrate takes one second of the stream and the queue at its end and gives the next state.
fun nextBitrate(
    state: BitrateState,
    sample: StreamSample,
    queueMs: Double? = null,
): BitrateState {
    val aged =
        state.copy(
            sinceCut = state.sinceCut?.plus(1),
            sinceFall = state.sinceFall?.plus(1),
            cautious = state.cautious?.let { if (it != 0) it - 1 else it },
        )
    return judge(aged, sample, queueMs).copy(lastKbps = sample.kbps)
}

private fun judge(
    start: BitrateState,
    sample: StreamSample,
    queueMs: Double?,
): BitrateState {
    var state = start
    val rtt = sample.rttMs
    val leastRtt =
        if (rtt == null) {
            state.leastRtt
        } else {
            min(rtt, state.leastRtt?.let { it + BITRATE.rttDriftMs } ?: rtt)
        }
    state = state.copy(leastRtt = leastRtt)
    val fill = filling(state, sample, queueMs)
    if (streamDelay(sample) == null && fill == null) return state

    if (fill != null) {
        val losing = sample.lostNow > (sample.lostNow + sample.receivedNow) * BITRATE.lossShare
        if (fill != Fill.DEEP && sample.kbps < state.target * 0.8 && !losing) return state.copy(calm = 0, rest = max(0, state.rest - 1))
        val last = state.lastKbps
        if (!losing && last != null && last < state.target * BITRATE.stallShare) {
            return state.copy(calm = 0, rest = max(0, state.rest - 1))
        }
        val fell = queueMs != null && queueMs >= BITRATE.deepQueueMs
        val cut = cutAt(state, cameOf(state, sample.kbps, fell), downShare(queueMs, fill == Fill.DEEP), fill == Fill.DEEP)
        if (state.rest > 0 && cut.target >= state.target * BITRATE.fallShare) return state.copy(calm = 0, rest = state.rest - 1)
        return cut
    }

    if (sample.decodedNow == 0 && sample.receivedNow > 0) return state
    if (state.rest > 0) return state.copy(calm = 0, rest = state.rest - 1)
    if (state.target >= BITRATE.stationLeast && sample.kbps >= state.target * 0.8) {
        val now = min(BITRATE.overMost, max(1.0, sample.kbps.toDouble() / state.target))
        state = state.copy(over = state.over?.let { it + (now - it) * BITRATE.overSmoothing } ?: now)
    }
    val calm = state.calm + 1
    val under = state.estimate?.let { (it * BITRATE.nearShare) / (state.over ?: 1.0) }
    val near = under != null && state.target >= under - BITRATE.step
    val small = near || (state.cautious ?: 0) > 0
    val wait =
        if (near) {
            (state.nearWait ?: BITRATE.nearSeconds)
        } else if (small) {
            BITRATE.nearSeconds
        } else {
            BITRATE.farSeconds
        }
    if (calm < wait) return state.copy(calm = calm)
    if (sample.kbps < state.target * 0.8) return state.copy(calm = 0)
    val far = state.target * BITRATE.farUp
    val up =
        if (small) {
            stepped(state, state.target * BITRATE.nearUp, ::ceil)
        } else if (under != null && far > under) {
            stepped(state, under, ::floor)
        } else {
            stepped(state, far, ::ceil)
        }
    val target = max(state.target, up)
    if (state.estimate != null && sample.kbps > state.estimate * (1 + BITRATE.sameShare)) {
        return state.copy(target = target, estimate = null, nearWait = null, calm = 0)
    }
    return state.copy(target = target, calm = 0)
}

// bitrateMessage asks the station for the bitrate; fps "full" or "low" as on the site.
fun bitrateMessage(
    kbps: Int,
    fps: String? = null,
): String {
    val o = JSONObject().put("type", "bitrate").put("kbps", kbps)
    if (fps != null) o.put("fps", fps)
    return o.toString()
}
