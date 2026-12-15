package org.pixelcloud.tv

import android.content.Context
import android.util.Log
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import org.pixelcloud.tv.keys.Keys
import org.pixelcloud.tv.keys.StationTrust
import org.pixelcloud.tv.keys.TrustResult
import org.pixelcloud.tv.rate.FrameDelay
import org.pixelcloud.tv.rate.Regulator
import org.webrtc.DataChannel
import org.webrtc.IceCandidate
import org.webrtc.MediaConstraints
import org.webrtc.MediaStream
import org.webrtc.PeerConnection
import org.webrtc.PeerConnectionFactory
import org.webrtc.RtpReceiver
import org.webrtc.SdpObserver
import org.webrtc.SessionDescription
import org.webrtc.audio.JavaAudioDeviceModule
import java.nio.ByteBuffer
import java.util.concurrent.CompletableFuture
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

// PlaySession is play/session.ts on the TV: the signaling WebSocket GET /play, the answer to the
// station's offer, the data channels, and a reconnect with the same session when a connection breaks.
// session.ts — EndReason: why a session ended. RESTART: the session is gone, a new one can start; LOGIN: the
// login expired or was revoked; BLOCKED: the account is blocked; ERROR: anything else, the message says what.
enum class EndReason { RESTART, LOGIN, BLOCKED, ERROR }

class PlaySession(
    private val ctx: Context,
    private val sessionId: String,
    private val codec: String,
    private val onState: (String) -> Unit,
    private val onEnd: (EndReason, String) -> Unit,
    private val onPad: () -> Unit = {},
    private val onWarning: (String) -> Unit = {},
) {
    companion object {
        const val TAG = "PCPLAY"
        const val RECONNECT_WINDOW_MS = 5 * 60 * 1000L

        private var factory: PeerConnectionFactory? = null

        fun factory(ctx: Context): PeerConnectionFactory {
            factory?.let { return it }
            PeerConnectionFactory.initialize(
                PeerConnectionFactory.InitializationOptions.builder(ctx.applicationContext).createInitializationOptions(),
            )
            val adm = JavaAudioDeviceModule.builder(ctx.applicationContext).createAudioDeviceModule()
            return PeerConnectionFactory.builder()
                .setAudioDeviceModule(adm)
                .setVideoDecoderFactory(SurfaceDecoderFactory())
                .createPeerConnectionFactory()
                .also { factory = it }
        }
    }

    // Everything runs on one thread, as the page's handlers run on its one.
    private val loop = Executors.newSingleThreadScheduledExecutor()
    private var socket: WebSocket? = null
    private var peer: PeerConnection? = null
    private val pending = ArrayList<IceCandidate>()
    private var remoteSet = false
    private var stopped = false
    private var disconnectedAt = 0L
    private var loginRefreshed = false
    private var attempt = 0

    // Read by the pad's thread.
    @Volatile private var pad: DataChannel? = null

    @Volatile private var input: DataChannel? = null

    @Volatile private var regulator: Regulator? = null

    // The player's choices the regulator carries over every connection (frameRate.ts, the overlay).
    @Volatile var fps: String? = null
        set(v) {
            field = v
            regulator?.let {
                it.fps = v
                it.ask()
            }
        }

    @Volatile var statsToStation = false
        set(v) {
            field = v
            regulator?.statsToStation = v
        }
    val status get() = regulator?.status

    private fun sendInput(text: String): Boolean {
        val ch = input?.takeIf { it.state() == DataChannel.State.OPEN } ?: return false
        return ch.send(DataChannel.Buffer(ByteBuffer.wrap(text.toByteArray()), false))
    }

    fun start() = loop.execute { connect() }

    // sendPad sends on the pad channel, or on input while pad is not open (play/usePlaySession.ts);
    // false while neither is open.
    fun sendPad(text: String): Boolean {
        val ch =
            pad?.takeIf { it.state() == DataChannel.State.OPEN }
                ?: input?.takeIf { it.state() == DataChannel.State.OPEN } ?: return false
        return ch.send(DataChannel.Buffer(ByteBuffer.wrap(text.toByteArray()), false))
    }

    // leave keeps the session: the station pauses it for 5 minutes.
    fun leave() =
        loop.execute {
            stopped = true
            closeConnection()
            loop.shutdown()
        }

    private fun connect() {
        if (stopped) return
        closeConnection()
        pending.clear()
        onState(if (attempt == 0) "Starting the game on the server" else "Connection lost. Reconnecting")
        val req = Request.Builder().url(Api.socketUrl()).build()
        socket =
            Api.http.newWebSocket(
                req,
                object : WebSocketListener() {
                    override fun onOpen(
                        webSocket: WebSocket,
                        response: Response,
                    ) {
                        webSocket.send(JSONObject().put("session_id", sessionId).put("message_type", "answer").toString())
                    }

                    override fun onMessage(
                        webSocket: WebSocket,
                        text: String,
                    ) = loop.execute { if (webSocket === socket) onMessage(text) }

                    // OkHttp reports the server's close frame in onClosing; onClosed comes only after ours.
                    override fun onClosing(
                        webSocket: WebSocket,
                        code: Int,
                        reason: String,
                    ) {
                        webSocket.close(1000, null)
                        loop.execute { if (webSocket === socket) onClose(code) }
                    }

                    override fun onClosed(
                        webSocket: WebSocket,
                        code: Int,
                        reason: String,
                    ) = loop.execute { if (webSocket === socket) onClose(code) }

                    override fun onFailure(
                        webSocket: WebSocket,
                        t: Throwable,
                        response: Response?,
                    ) = loop.execute {
                        if (webSocket === socket) onClose(response?.code?.let { if (it == 401) 4401 else 1006 } ?: 1006)
                    }
                },
            )
    }

    private fun send(msg: JSONObject) {
        socket?.send(msg.toString())
    }

    private fun onMessage(raw: String) {
        val msg = runCatching { JSONObject(raw) }.getOrNull() ?: return
        val type = msg.optString("message_type").removePrefix("MESSAGE_TYPE_").lowercase()
        if (type == "offer") {
            val sd = msg.optJSONObject("session_description") ?: return
            answer(sd.getString("sdp"), msg.optString("station_cert"))
        } else if (type == "candidate") {
            val c = msg.optJSONObject("ice_candidate") ?: return
            val ice = IceCandidate(c.optString("sdp_mid"), c.optInt("sdp_mline_index"), c.optString("candidate"))
            if (peer != null && remoteSet) peer?.addIceCandidate(ice) else pending += ice
        }
    }

    // Every connection gets a new offer, so it gets a new peer.
    private fun answer(
        offer: String,
        stationCert: String,
    ) {
        closePeer()
        remoteSet = false
        val identity = CompletableFuture<DataChannel>()
        val keys = CompletableFuture<DataChannel>()
        val config =
            PeerConnection.RTCConfiguration(Api.iceServers()).apply {
                sdpSemantics = PeerConnection.SdpSemantics.UNIFIED_PLAN
            }
        lateinit var self: PeerConnection
        val p =
            factory(ctx).createPeerConnection(
                config,
                object : PeerConnection.Observer {
                    override fun onIceCandidate(c: IceCandidate) =
                        loop.execute {
                            if (peer !== self) return@execute
                            send(
                                JSONObject().put("message_type", "candidate").put(
                                    "ice_candidate",
                                    JSONObject().put("candidate", c.sdp).put("sdp_mid", c.sdpMid).put("sdp_mline_index", c.sdpMLineIndex),
                                ),
                            )
                        }

                    override fun onConnectionChange(state: PeerConnection.PeerConnectionState) =
                        loop.execute {
                            if (peer !== self) return@execute
                            Log.i(TAG, "connection $state")
                            when (state) {
                                PeerConnection.PeerConnectionState.CONNECTED -> {
                                    attempt = 0
                                    disconnectedAt = 0
                                    loginRefreshed = false
                                    regulator?.stop()
                                    VideoSurface.frames = FrameDelay()
                                    regulator =
                                        Regulator(self, loop, VideoSurface.frames, ::sendInput).also {
                                            it.onUndecoded = { scheduleReconnect() }
                                            it.fps = fps
                                            it.statsToStation = statsToStation
                                            it.start()
                                        }
                                    onState("")
                                }
                                PeerConnection.PeerConnectionState.FAILED -> scheduleReconnect()
                                else -> {}
                            }
                        }

                    override fun onDataChannel(ch: DataChannel) =
                        loop.execute {
                            if (peer !== self) return@execute
                            Log.i(TAG, "channel ${ch.label()}")
                            when (ch.label()) {
                                "pad" -> {
                                    pad = ch
                                    onPad()
                                    ch.registerObserver(
                                        object : DataChannel.Observer {
                                            override fun onBufferedAmountChange(l: Long) {}

                                            override fun onStateChange() {
                                                if (ch.state() == DataChannel.State.OPEN) onPad()
                                            }

                                            override fun onMessage(buf: DataChannel.Buffer) {
                                                val bytes = ByteArray(buf.data.remaining()).also { buf.data.get(it) }
                                                Rumble.play(String(bytes), regulator?.status?.sample?.rttMs)
                                            }
                                        },
                                    )
                                }
                                "input" -> input = ch
                                "identity" -> identity.complete(ch)
                                "keys" -> keys.complete(ch)
                            }
                        }

                    override fun onSignalingChange(s: PeerConnection.SignalingState) {}

                    override fun onIceConnectionChange(s: PeerConnection.IceConnectionState) {}

                    override fun onIceConnectionReceivingChange(b: Boolean) {}

                    override fun onIceGatheringChange(s: PeerConnection.IceGatheringState) {}

                    override fun onIceCandidatesRemoved(c: Array<out IceCandidate>) {}

                    override fun onAddStream(s: MediaStream) {}

                    override fun onRemoveStream(s: MediaStream) {}

                    override fun onRenegotiationNeeded() {}

                    override fun onAddTrack(
                        r: RtpReceiver,
                        s: Array<out MediaStream>,
                    ) {}
                },
            ) ?: run {
                end(EndReason.ERROR, "The connection to the server could not be made.")
                return
            }
        self = p
        peer = p

        p.setRemoteDescription(
            object : Sdp() {
                override fun onSetSuccess() =
                    loop.execute {
                        if (peer !== p) return@execute
                        remoteSet = true
                        for (c in pending) p.addIceCandidate(c)
                        pending.clear()
                        p.createAnswer(
                            object : Sdp() {
                                override fun onCreateSuccess(sd: SessionDescription) =
                                    loop.execute {
                                        val local = SessionDescription(sd.type, Sdp.preferFirst(sd.description, codec))
                                        p.setLocalDescription(
                                            object : Sdp() {
                                                override fun onSetSuccess() =
                                                    loop.execute {
                                                        send(
                                                            JSONObject().put("message_type", "answer")
                                                                .put(
                                                                    "session_description",
                                                                    JSONObject().put("sdp", local.description).put("type", "answer"),
                                                                ),
                                                        )
                                                        val current = { peer === p && !stopped }
                                                        val trust =
                                                            CompletableFuture.supplyAsync {
                                                                StationTrust.check(
                                                                    BuildConfig.OWNER_KEY,
                                                                    stationCert,
                                                                    offer,
                                                                    local.description,
                                                                ) { nonce -> askStation(identity, nonce) }
                                                            }
                                                        trust.thenAccept { r -> Log.i(TAG, "station check $r") }
                                                        keys.thenAccept {
                                                                ch ->
                                                            loop.execute { if (current()) keysChannel(ch, trust, current) }
                                                        }
                                                    }

                                                override fun onSetFailure(e: String) =
                                                    loop.execute {
                                                        end(
                                                            EndReason.ERROR,
                                                            "The answer to the server was not accepted: $e",
                                                        )
                                                    }
                                            },
                                            local,
                                        )
                                    }

                                override fun onCreateFailure(e: String) =
                                    loop.execute {
                                        end(
                                            EndReason.ERROR,
                                            "The answer to the server could not be made: $e",
                                        )
                                    }
                            },
                            MediaConstraints(),
                        )
                    }

                override fun onSetFailure(e: String) = loop.execute { end(EndReason.ERROR, "The server's offer was not accepted: $e") }
            },
            SessionDescription(SessionDescription.Type.OFFER, offer),
        )
    }

    // askStation sends a nonce on the station's identity channel and waits for its signature.
    private fun askStation(
        identity: CompletableFuture<DataChannel>,
        nonce: String,
    ): String {
        val ch = identity.get(15, TimeUnit.SECONDS)
        val answer = CompletableFuture<String>()
        ch.registerObserver(
            object : DataChannel.Observer {
                override fun onBufferedAmountChange(l: Long) {}

                override fun onStateChange() {}

                override fun onMessage(buf: DataChannel.Buffer) {
                    val bytes = ByteArray(buf.data.remaining()).also { buf.data.get(it) }
                    answer.complete(runCatching { JSONObject(String(bytes)).getString("signature") }.getOrDefault(""))
                }
            },
        )
        val msg = DataChannel.Buffer(ByteBuffer.wrap(JSONObject().put("nonce", nonce).toString().toByteArray()), false)
        val deadline = System.currentTimeMillis() + 15_000
        while (ch.state() != DataChannel.State.OPEN && System.currentTimeMillis() < deadline) Thread.sleep(50)
        ch.send(msg)
        return answer.get(15, TimeUnit.SECONDS)
    }

    // keysChannel is session.ts — startGame: a station that passed the check gets the player's keys,
    // any other a clean profile; without the keys open on this TV the game starts clean too.
    private fun keysChannel(
        ch: DataChannel,
        trust: CompletableFuture<TrustResult>,
        current: () -> Boolean,
    ) {
        var answered = false
        var running: (() -> Unit)? = null
        ch.registerObserver(
            object : DataChannel.Observer {
                override fun onBufferedAmountChange(l: Long) {}

                override fun onStateChange() {}

                override fun onMessage(buf: DataChannel.Buffer) {
                    val bytes = ByteArray(buf.data.remaining()).also { buf.data.get(it) }
                    val msg = runCatching { JSONObject(String(bytes)) }.getOrNull() ?: return
                    loop.execute {
                        if (!current()) return@execute
                        val state = msg.optString("state")
                        Log.i(TAG, "keys $state")
                        val signIn = msg.optJSONObject("steam_sign_in")
                        when {
                            signIn != null ->
                                trust.thenAccept { r ->
                                    if (r is TrustResult.Ok && r.trusted && Keys.unlocked != null) {
                                        runCatching {
                                            Keys.keepSignIn(
                                                signIn,
                                            )
                                        }.onFailure { Log.w(TAG, "the Steam sign-in was not kept", it) }
                                    }
                                }
                            state == "failed" -> end(EndReason.ERROR, "The game did not start on the server: ${msg.optString("reason")}")
                            state == "waiting" && !answered -> {
                                answered = true
                                onState("Opening your saved games")
                                trust.thenAccept { r ->
                                    val given = give(r)
                                    loop.execute {
                                        if (!current() || ch.state() != DataChannel.State.OPEN) return@execute
                                        if (given == null) return@execute
                                        running = given.second
                                        ch.send(DataChannel.Buffer(ByteBuffer.wrap(given.first.toString().toByteArray()), false))
                                    }
                                }
                            }
                            state == "starting" -> onState("Starting the game")
                            state == "running" -> {
                                running?.invoke()
                                running = null
                                onState("")
                            }
                        }
                    }
                }
            },
        )
    }

    // give is session.ts — giveKeys; null when the session ends instead.
    private fun give(r: TrustResult): Pair<JSONObject, () -> Unit>? {
        val clean = JSONObject().put("clean", true) to {}
        if (r !is TrustResult.Ok) {
            onWarning(
                "This server could not be verified (${(r as TrustResult.Failed).reason}). Your saved games stay off it: this game starts afresh. Do not enter passwords in it.",
            )
            return clean
        }
        if (Keys.unlocked == null) {
            onWarning("Your saved games are not open on this device.")
            return clean
        }
        return try {
            Keys.sessionKeys(r.trusted)
        } catch (e: Exception) {
            loop.execute { end(EndReason.ERROR, e.message ?: e.toString()) }
            null
        }
    }

    private fun onClose(code: Int) {
        socket = null
        if (stopped) return
        Log.i(TAG, "socket closed $code")
        when (code) {
            4404, 4503 -> end(EndReason.RESTART, "")
            4401 ->
                if (loginRefreshed) {
                    end(EndReason.LOGIN, "")
                } else {
                    loginRefreshed = true
                    if (Api.refresh()) connect() else end(EndReason.LOGIN, "")
                }
            4403 -> end(EndReason.BLOCKED, "")
            4400 -> end(EndReason.ERROR, "The server did not accept a message of the game.")
            else -> scheduleReconnect()
        }
    }

    private fun scheduleReconnect() {
        if (stopped) return
        if (disconnectedAt == 0L) disconnectedAt = System.currentTimeMillis()
        if (System.currentTimeMillis() - disconnectedAt >= RECONNECT_WINDOW_MS) {
            end(EndReason.RESTART, "")
            return
        }
        attempt++
        val delay = minOf(1000L * attempt, 5000L)
        onState("Connection lost. Reconnecting")
        loop.schedule({ connect() }, delay, java.util.concurrent.TimeUnit.MILLISECONDS)
    }

    private fun end(
        reason: EndReason,
        message: String,
    ) {
        if (stopped) return
        stopped = true
        closeConnection()
        onEnd(reason, message)
    }

    private fun closePeer() {
        regulator?.stop()
        regulator = null
        pad = null
        input = null
        peer?.dispose()
        peer = null
    }

    private fun closeConnection() {
        socket?.close(1000, null)
        socket = null
        closePeer()
    }
}

// Sdp adapts libwebrtc's callback interface and keeps the answer's codec order (play/codec.ts).
open class Sdp : SdpObserver {
    override fun onCreateSuccess(sd: SessionDescription) {}

    override fun onSetSuccess() {}

    override fun onCreateFailure(e: String) {}

    override fun onSetFailure(e: String) {}

    companion object {
        // preferFirst moves the payload types of the codec to the head of the m=video line: the
        // station takes the first codec of the answer.
        fun preferFirst(
            sdp: String,
            codec: String,
        ): String {
            val lines = sdp.split("\r\n").toMutableList()
            val m = lines.indexOfFirst { it.startsWith("m=video") }
            if (m < 0) return sdp
            val want =
                lines.mapNotNull { l ->
                    Regex("^a=rtpmap:(\\d+) ([^/]+)/").find(l)?.let {
                            r ->
                        r.groupValues[1].takeIf { r.groupValues[2].equals(codec, true) }
                    }
                }.toSet()
            if (want.isEmpty()) return sdp
            val parts = lines[m].split(" ")
            val head = parts.take(3)
            val pts = parts.drop(3)
            lines[m] = (head + pts.filter { it in want } + pts.filter { it !in want }).joinToString(" ")
            return lines.joinToString("\r\n")
        }
    }
}
