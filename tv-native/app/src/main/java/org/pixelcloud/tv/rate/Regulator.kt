package org.pixelcloud.tv.rate

import android.util.Log
import org.webrtc.PeerConnection
import org.webrtc.RTCStats
import org.webrtc.RTCStatsReport
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

// The bitrate loop of usePlaySession.ts on the TV: once a second getStats, the controller,
// and the request to the station; between the seconds a queue the frames show is cut at once.
// The buffer pin (as in the site's latency.ts) and the stats overlay messages come later.
class Regulator(
    private val peer: PeerConnection,
    private val loop: ScheduledExecutorService,
    private val frames: FrameDelay,
    private val send: (String) -> Boolean,
) {
    companion object {
        const val TAG = "PCRATE"
        const val QUICK_MS = 250L
        const val BITRATE_REPEAT_SECONDS = 5
        const val UNDECODED_SECONDS = 3

        // How long after a second with a loss the buffer keeps its margin for resends (usePlaySession.ts).
        const val LOSSY_SECONDS = 10

        // lastBitrate: what the app asked lately, under which a new connection starts.
        @Volatile private var last: Pair<Int, Long>? = null

        fun lastBitrate(): Int? = last?.takeIf { System.currentTimeMillis() - it.second < BITRATE.reconnectMemoryMs }?.first
    }

    private var before: Map<String, Any>? = null
    private var state: BitrateState? = null
    private var asked: Int? = null
    private var sinceAsked = 0
    private var undecoded = 0
    private var tasks = emptyList<ScheduledFuture<*>>()
    var onUndecoded: () -> Unit = {}

    // The player's frame rate as the bitrate message carries it (frameRate.ts — fpsChoice).
    @Volatile var fps: String? = null

    // The overlay is on: the second's stats go to the station's log too, as the site's do.
    @Volatile var statsToStation = false

    // What the overlay shows of the last second.
    @Volatile var status: StreamStatus? = null
    private var pinned: Int? = null
    private var lossSeconds = 0
    private var path: ConnectionPath? = null
    private var lost = 0
    private var dropped = 0

    // ask sends the request again at once: the player chose another frame rate.
    fun ask() = loop.execute { asked = null }

    fun start() {
        tasks =
            listOf(
                loop.scheduleAtFixedRate({ peer.getStats { r -> loop.execute { second(r) } } }, 1000, 1000, TimeUnit.MILLISECONDS),
                loop.scheduleAtFixedRate(::quick, QUICK_MS, QUICK_MS, TimeUnit.MILLISECONDS),
            )
    }

    fun stop() = tasks.forEach { it.cancel(false) }

    private fun now() = System.nanoTime() / 1e6

    private fun second(report: RTCStatsReport) {
        val all = report.statsMap.values
        val video = all.firstOrNull { it.type == "inbound-rtp" && it.members["kind"] == "video" } ?: return
        val m = video.members
        val b = before
        before = m

        fun since(k: String): Double = num(m[k]) - num(b?.get(k))
        val pair = all.firstOrNull { it.type == "candidate-pair" && it.members["nominated"] == true && it.members["state"] == "succeeded" }
        val emitted = since("jitterBufferEmittedCount")
        val decoded = since("framesDecoded")
        val sample =
            StreamSample(
                kbps = if (b != null) Math.round(since("bytesReceived") * 8 / 1000).toInt() else 0,
                lostNow = if (b != null) maxOf(0.0, since("packetsLost")).toInt() else 0,
                receivedNow = if (b != null) since("packetsReceived").toInt() else 0,
                decodedNow = if (b != null) decoded.toInt() else null,
                jitterMs = if (emitted > 0) since("jitterBufferDelay") / emitted * 1000 else null,
                decodeMs = null,
                rttMs = (pair?.members?.get("currentRoundTripTime") as? Double)?.times(1000),
            )
        // The watchdog: frames come and none is decoded — a new connection brings a new decoder.
        undecoded = if (sample.decodedNow == 0 && sample.receivedNow > 0) undecoded + 1 else 0
        if (undecoded >= UNDECODED_SECONDS) {
            undecoded = 0
            onUndecoded()
            return
        }

        val queue = frames.queueMs(now())
        path = path ?: path(all, pair)
        lost = num(m["packetsLost"]).toInt()
        dropped = num(m["framesDropped"]).toInt()
        // The buffer the station pins: the frames' spread within the delay's budget,
        // a margin for resends while the path loses packets.
        val nacks = since("nackCount")
        lossSeconds = if (sample.lostNow > 0 || nacks > 0) LOSSY_SECONDS else maxOf(0, lossSeconds - 1)
        val pin = bufferMs("", state?.leastRtt, frames.spreadMs(), pinned, path == ConnectionPath.LAN, lossSeconds > 0)
        pinned = pin
        val _ = send(latencyMessage(pin))
        val s = state
        state = if (s != null) nextBitrate(s, sample, queue) else path(all, pair)?.let { startBitrate(it, lastBitrate()) }
        status =
            StreamStatus(
                sample, state?.target, pin, queue, path, lost, dropped,
                num(m["keyFramesDecoded"]).toInt(), num(m["pliCount"]).toInt(), m["frameWidth"]?.let { num(it).toInt() },
                m["frameHeight"]?.let { num(it).toInt() }, num(m["framesPerSecond"]).toInt(), state?.estimate,
            )
        if (statsToStation) {
            val _ = send(statsMessage(status!!, fps))
        }
        val target = state?.target ?: return
        last = target to System.currentTimeMillis()
        Log.i(
            TAG,
            "kbps ${sample.kbps} target $target queue $queue rtt ${sample.rttMs} lost ${sample.lostNow} est ${state?.estimate} " +
                "jitter ${sample.jitterMs?.let { "%.0f".format(it) }} decoded ${sample.decodedNow}",
        )
        sinceAsked++
        if (target != asked || sinceAsked >= BITRATE_REPEAT_SECONDS) {
            if (send(bitrateMessage(target, fps))) {
                asked = target
                sinceAsked = 0
            }
        }
    }

    private fun quick() {
        val s = state ?: return
        val queue = frames.queueMs(now()) ?: return
        val cut = atQueue(s, queue) ?: return
        state = cut
        Log.i(TAG, "quick cut ${cut.target} queue $queue")
        if (send(bitrateMessage(cut.target, fps))) {
            asked = cut.target
            sinceAsked = 0
        }
    }

    // path is ice.ts's connectionPath.
    private fun path(
        all: Collection<RTCStats>,
        pair: RTCStats?,
    ): ConnectionPath? {
        pair ?: return null
        val local = all.firstOrNull { it.id == pair.members["localCandidateId"] }?.members?.get("candidateType") ?: return null
        if (local == "relay") return ConnectionPath.RELAY
        val remote = all.firstOrNull { it.id == pair.members["remoteCandidateId"] }?.members?.get("candidateType")
        return if (remote == "host") ConnectionPath.LAN else ConnectionPath.DIRECT
    }

    private fun num(v: Any?): Double =
        when (v) {
            is Number -> v.toDouble()
            is java.math.BigInteger -> v.toDouble()
            else -> 0.0
        }
}

// StreamStatus is usePlaySession.ts's StreamStatus: what the overlay shows of the last second.
data class StreamStatus(
    val sample: StreamSample,
    val target: Int?,
    val pinnedMs: Int,
    val queueMs: Double?,
    val path: ConnectionPath?,
    val lost: Int,
    val dropped: Int,
    val keyFrames: Int,
    val keyFramesAsked: Int,
    val width: Int?,
    val height: Int?,
    val fps: Int,
    val estimate: Double?,
)

// statsMessage is sample.ts's: the second as the station's log takes it; -1 is a value not had.
fun statsMessage(
    st: StreamStatus,
    frameRate: String?,
): String {
    fun ms(v: Double?) = v?.let { Math.round(it).toInt() } ?: -1
    val s = st.sample
    val o =
        org.json.JSONObject()
            .put("rtt", ms(s.rttMs)).put("jitter", ms(s.jitterMs)).put("decode", ms(s.decodeMs)).put("delay", ms(streamDelay(s)))
            .put("kbps", s.kbps).put("target", st.target ?: -1).put("fps", st.fps).put("lost", s.lostNow).put("received", s.receivedNow)
            .put("key_frames", st.keyFrames).put("key_frames_asked", st.keyFramesAsked)
            .put("mode", "fast").put("buffer_ms", st.pinnedMs)
            .put(
                "frame_rate",
                when (frameRate) {
                    "low" -> "30"
                    "full" -> "60"
                    else -> "auto"
                },
            )
            .put("queue_ms", ms(st.queueMs)).put("estimate_kbps", ms(st.estimate))
    return org.json.JSONObject().put("type", "stats").put("stats", o).toString()
}
