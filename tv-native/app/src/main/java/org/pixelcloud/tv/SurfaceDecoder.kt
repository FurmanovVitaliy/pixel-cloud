package org.pixelcloud.tv

import android.media.MediaCodec
import android.media.MediaFormat
import android.os.Build
import android.util.Log
import android.view.Surface
import org.webrtc.EncodedImage
import org.webrtc.JavaI420Buffer
import org.webrtc.VideoCodecInfo
import org.webrtc.VideoCodecStatus
import org.webrtc.VideoDecoder
import org.webrtc.VideoDecoderFactory
import org.webrtc.VideoFrame
import java.util.concurrent.atomic.AtomicReference

// Video past GL: libwebrtc hands over the encoded frames, MediaCodec shows them straight
// on the Surface of a SurfaceView, the TV's video plane. Upward only a 2×2 stand-in frame goes, so
// libwebrtc's own counters keep running; nothing draws it.
object VideoSurface {
    val surface = AtomicReference<Surface?>(null)
    val stats = DecodeStats()

    // The frames' arrival against their send time, for the queue; new for each connection.
    @Volatile var frames = org.pixelcloud.tv.rate.FrameDelay()
}

class DecodeStats {
    private val lock = Any()
    private var received = 0
    private var decoded = 0
    private var shown = 0
    private var bytes = 0L
    private val decodeMs = ArrayList<Long>()
    private val showMs = ArrayList<Long>()

    @Volatile var codec = ""

    @Volatile var size = ""

    fun onReceived(n: Int) =
        synchronized(lock) {
            received++
            bytes += n
        }

    fun onDecoded(ms: Long) =
        synchronized(lock) {
            decoded++
            decodeMs += ms
        }

    fun onShown(ms: Long) =
        synchronized(lock) {
            shown++
            showMs += ms
        }

    // Shown is the last second of the decoder: from a frame's arrival to the screen (mean, most).
    data class Shown(val received: Int, val decoded: Int, val shown: Int, val meanMs: Double?, val mostMs: Long?)

    @Volatile var last: Shown? = null

    // line gives the last second's numbers and starts the next second.
    fun line(): String =
        synchronized(lock) {
            last = Shown(received, decoded, shown, if (showMs.isEmpty()) null else showMs.average(), showMs.maxOrNull())
            val s =
                "$codec $size  rx $received fps ${"%.1f".format(bytes * 8 / 1e6)} Mbps | dec $decoded | shown $shown\n" +
                    "приём→декод мс p50/p95/max ${pct(decodeMs)} | приём→показ ${pct(showMs)}"
            received = 0
            decoded = 0
            shown = 0
            bytes = 0
            decodeMs.clear()
            showMs.clear()
            s
        }

    private fun pct(v: ArrayList<Long>): String {
        if (v.isEmpty()) return "-"
        v.sort()
        return "${v[v.size / 2]}/${v[v.size * 95 / 100]}/${v.last()}"
    }
}

class SurfaceDecoderFactory : VideoDecoderFactory {
    // The station offers H.265, H.264 and AV1; the answer keeps those listed here.
    override fun getSupportedCodecs(): Array<VideoCodecInfo> =
        arrayOf(
            VideoCodecInfo("AV1", mapOf(), listOf()),
            VideoCodecInfo("H265", mapOf(), listOf()),
            VideoCodecInfo("H264", h264("640c1f"), listOf()),
            VideoCodecInfo("H264", h264("42e01f"), listOf()),
        )

    private fun h264(profile: String) =
        mapOf(
            VideoCodecInfo.H264_FMTP_PROFILE_LEVEL_ID to profile,
            VideoCodecInfo.H264_FMTP_LEVEL_ASYMMETRY_ALLOWED to "1",
            VideoCodecInfo.H264_FMTP_PACKETIZATION_MODE to "1",
        )

    override fun createDecoder(info: VideoCodecInfo): VideoDecoder? =
        when (info.name.uppercase()) {
            "AV1" -> SurfaceDecoder("video/av01", "AV1")
            "H265" -> SurfaceDecoder("video/hevc", "H265")
            "H264" -> SurfaceDecoder("video/avc", "H264")
            else -> null
        }
}

class SurfaceDecoder(private val mime: String, private val name: String) : VideoDecoder {
    companion object {
        const val TAG = "PCVIDEO"
    }

    private var codec: MediaCodec? = null
    private var callback: VideoDecoder.Callback? = null
    private var width = 1920
    private var height = 1080
    private var outThread: Thread? = null

    @Volatile private var running = false
    private val stand = JavaI420Buffer.allocate(2, 2)

    override fun initDecode(
        settings: VideoDecoder.Settings,
        callback: VideoDecoder.Callback,
    ): VideoCodecStatus {
        this.callback = callback
        if (settings.width > 0) width = settings.width
        if (settings.height > 0) height = settings.height
        return if (start()) VideoCodecStatus.OK else VideoCodecStatus.FALLBACK_SOFTWARE
    }

    private fun start(): Boolean {
        val surface =
            VideoSurface.surface.get() ?: run {
                Log.w(TAG, "no surface")
                return false
            }
        return try {
            val c = MediaCodec.createDecoderByType(mime)
            try {
                c.configure(format(true), surface, null, 0)
            } catch (e: Exception) {
                // The TV's OMX decoders refuse KEY_LOW_LATENCY (seen in a prototype).
                c.release()
                return startPlain(surface)
            }
            begin(c)
            true
        } catch (e: Exception) {
            Log.e(TAG, "start $mime", e)
            false
        }
    }

    private fun startPlain(surface: Surface): Boolean =
        try {
            val c = MediaCodec.createDecoderByType(mime)
            c.configure(format(false), surface, null, 0)
            begin(c)
            true
        } catch (e: Exception) {
            Log.e(TAG, "start $mime", e)
            false
        }

    private fun format(lowLatency: Boolean): MediaFormat {
        val f = MediaFormat.createVideoFormat(mime, width, height)
        if (lowLatency) {
            if (Build.VERSION.SDK_INT >= 30) f.setInteger(MediaFormat.KEY_LOW_LATENCY, 1)
            f.setInteger(MediaFormat.KEY_PRIORITY, 0)
        }
        return f
    }

    private fun begin(c: MediaCodec) {
        c.setOnFrameRenderedListener({ _, ptsUs, nanoTime ->
            VideoSurface.stats.onShown((nanoTime / 1000 - ptsUs) / 1000)
        }, null)
        c.start()
        codec = c
        running = true
        VideoSurface.stats.codec = name
        VideoSurface.stats.size = "${width}x$height"
        Log.i(TAG, "decoder ${c.name} $mime ${width}x$height")
        outThread = Thread(::drain, "pc-video-out").also { it.start() }
    }

    // libwebrtc passes info as null; an exception out of here aborts the app in its JNI check, so none leaves.
    override fun decode(
        frame: EncodedImage,
        info: VideoDecoder.DecodeInfo?,
    ): VideoCodecStatus =
        try {
            decodeFrame(frame, info)
        } catch (e: Throwable) {
            Log.e(TAG, "decode", e)
            VideoCodecStatus.ERROR
        }

    private fun decodeFrame(
        frame: EncodedImage,
        info: VideoDecoder.DecodeInfo?,
    ): VideoCodecStatus {
        val c = codec ?: return VideoCodecStatus.UNINITIALIZED
        if (frame.encodedWidth > 0 && (frame.encodedWidth != width || frame.encodedHeight != height)) {
            // A new size comes with a key frame; a fresh decoder takes it.
            width = frame.encodedWidth
            height = frame.encodedHeight
            stop()
            if (!start()) return VideoCodecStatus.ERROR
            return decodeFrame(frame, info)
        }
        val data = frame.buffer
        val n = data.remaining()
        VideoSurface.stats.onReceived(n)
        // UNKNOWN: whether captureTimeMs on the receiving side follows the RTP timestamp; any send-side
        // clock serves the queue, 0 leaves it unknown.
        if (frame.captureTimeMs > 0) VideoSurface.frames.add(System.nanoTime() / 1e6, frame.captureTimeMs * 90)
        return try {
            val idx = c.dequeueInputBuffer(100_000)
            if (idx < 0) return VideoCodecStatus.NO_OUTPUT
            val buf = c.getInputBuffer(idx)!!
            buf.clear()
            buf.put(data)
            val flags = if (frame.frameType == EncodedImage.FrameType.VideoFrameKey) MediaCodec.BUFFER_FLAG_KEY_FRAME else 0
            c.queueInputBuffer(idx, 0, n, System.nanoTime() / 1000, flags)
            callback?.onDecodedFrame(VideoFrame(stand.also { it.retain() }, 0, frame.captureTimeNs), null, null)
            VideoCodecStatus.OK
        } catch (e: Exception) {
            Log.e(TAG, "decode", e)
            VideoCodecStatus.ERROR
        }
    }

    private fun drain() {
        val info = MediaCodec.BufferInfo()
        while (running) {
            val c = codec ?: return
            try {
                val idx = c.dequeueOutputBuffer(info, 10_000)
                if (idx == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                    val f = c.outputFormat
                    VideoSurface.stats.size = "${f.getInteger(MediaFormat.KEY_WIDTH)}x${f.getInteger(MediaFormat.KEY_HEIGHT)}"
                }
                if (idx >= 0) {
                    VideoSurface.stats.onDecoded((System.nanoTime() / 1000 - info.presentationTimeUs) / 1000)
                    // Shown at once: the station already paces the frames, a queue here only adds delay.
                    c.releaseOutputBuffer(idx, true)
                }
            } catch (e: Exception) {
                if (running) Log.w(TAG, "drain", e)
                return
            }
        }
    }

    private fun stop() {
        running = false
        outThread?.join(200)
        val _ = runCatching { codec?.stop() }
        val _ = runCatching { codec?.release() }
        codec = null
    }

    override fun release(): VideoCodecStatus {
        stop()
        return VideoCodecStatus.OK
    }

    override fun getImplementationName() = "PixelCloudSurface/$name"
}
