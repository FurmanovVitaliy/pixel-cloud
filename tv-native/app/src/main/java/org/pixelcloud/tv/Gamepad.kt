package org.pixelcloud.tv

import android.os.Handler
import android.os.HandlerThread
import android.os.SystemClock
import android.os.VibrationEffect
import android.view.InputDevice
import android.view.KeyEvent
import android.view.MotionEvent
import org.json.JSONObject

// The pad channel's protocol (as in the site's play/gamepad.ts): the Standard Gamepad layout,
// btn6/btn7 analog, axes0/axes1 the sticks, Back+Start as Home (btn16), every message numbered (seq),
// a still state sent again every REPEAT_MS, Start held START_HOLD_MS hands the pad to the
// app's own menu.
class PadState {
    val buttons = FloatArray(17)
    var lx = 0f
    var ly = 0f
    var rx = 0f
    var ry = 0f

    // The d-pad of most pads comes as the hat axes, of some as keys; either presses it.
    var hatX = 0f
    var hatY = 0f

    fun copy() =
        PadState().also {
            buttons.copyInto(it.buttons)
            it.lx = lx
            it.ly = ly
            it.rx = rx
            it.ry = ry
            it.hatX = hatX
            it.hatY = hatY
        }
}

object PadMap {
    private val keys =
        mapOf(
            KeyEvent.KEYCODE_BUTTON_A to 0, KeyEvent.KEYCODE_BUTTON_B to 1,
            KeyEvent.KEYCODE_BUTTON_X to 2, KeyEvent.KEYCODE_BUTTON_Y to 3,
            KeyEvent.KEYCODE_BUTTON_L1 to 4, KeyEvent.KEYCODE_BUTTON_R1 to 5,
            KeyEvent.KEYCODE_BUTTON_L2 to 6, KeyEvent.KEYCODE_BUTTON_R2 to 7,
            KeyEvent.KEYCODE_BUTTON_SELECT to 8, KeyEvent.KEYCODE_BUTTON_START to 9,
            KeyEvent.KEYCODE_BUTTON_THUMBL to 10, KeyEvent.KEYCODE_BUTTON_THUMBR to 11,
            KeyEvent.KEYCODE_DPAD_UP to 12, KeyEvent.KEYCODE_DPAD_DOWN to 13,
            KeyEvent.KEYCODE_DPAD_LEFT to 14, KeyEvent.KEYCODE_DPAD_RIGHT to 15,
            KeyEvent.KEYCODE_BUTTON_MODE to 16,
        )

    fun button(keyCode: Int): Int? = keys[keyCode]

    fun isPad(device: InputDevice?): Boolean {
        val s = device?.sources ?: return false
        return s and InputDevice.SOURCE_GAMEPAD == InputDevice.SOURCE_GAMEPAD || s and InputDevice.SOURCE_JOYSTICK == InputDevice.SOURCE_JOYSTICK
    }

    // playerPad is findPlayerPad: the first real pad, past remotes. The play path asks it for the
    // controller's USB ids; the name in the bar is shownPad, which skips a virtual device the TV
    // reports ahead of the pad in the player's hands.
    // The pad last held comes first; past it, a real controller, never the TV's own "virtual-search",
    // which reports a gamepad without isVirtual and stands first in the list (seen on one TV):
    // rumble went to it and the station got its ids.
    fun playerPad(): InputDevice? {
        InputDevice.getDevice(lastRealId)?.takeIf {
            realPad(it) && it.sources and InputDevice.SOURCE_GAMEPAD == InputDevice.SOURCE_GAMEPAD
        }?.let { return it }
        return InputDevice.getDeviceIds().asSequence()
            .mapNotNull { InputDevice.getDevice(it) }
            .firstOrNull { realPad(it) && it.sources and InputDevice.SOURCE_GAMEPAD == InputDevice.SOURCE_GAMEPAD }
    }

    private var lastRealId = -1

    // note remembers the pad that just sent an event, so the bar names the one being held.
    fun note(device: InputDevice?) {
        if (device != null && realPad(device)) lastRealId = device.id
    }

    // shownPad is the pad the bar names: the one last held, else a real controller, never a
    // virtual device such as "virtual-search" that still reports itself as a gamepad.
    fun shownPad(): InputDevice? {
        InputDevice.getDevice(lastRealId)?.takeIf { realPad(it) }?.let { return it }
        val pads = InputDevice.getDeviceIds().asSequence().mapNotNull { InputDevice.getDevice(it) }.filter { realPad(it) }
        return pads.firstOrNull { (it.sources and InputDevice.SOURCE_JOYSTICK) == InputDevice.SOURCE_JOYSTICK }
            ?: pads.firstOrNull()
    }

    // A TV's own virtual input can report SOURCE_GAMEPAD without isVirtual. Its name says so.
    private fun realPad(d: InputDevice): Boolean {
        if (d.isVirtual || !isPad(d)) return false
        return !d.name.lowercase().contains("virtual")
    }

    // padTitle is the site's PadIndicator: drop a trailing "(Vendor: …)", then the first two words.
    fun padTitle(name: String?): String {
        if (name.isNullOrBlank()) return "No gamepad"
        val full = name.replace(Regex("""\s*\(.*\)\s*$"""), "").trim()
        return full.split(Regex("\\s+")).filter { it.isNotEmpty() }.take(2).joinToString(" ").ifEmpty { "No gamepad" }
    }

    // ids are the pad's USB ids as gamepadIds gives them, for the station's controller configuration.
    fun ids(d: InputDevice?): Pair<String, String> =
        if (d == null || d.vendorId == 0) "" to "" else "%04x".format(d.vendorId) to "%04x".format(d.productId)

    // wire is gamepadState: the state as the station reads it, Back+Start folded into Home.
    fun wire(s: PadState): JSONObject {
        val b = s.buttons.copyOf()
        if (s.hatY < -0.5f) b[12] = 1f
        if (s.hatY > 0.5f) b[13] = 1f
        if (s.hatX < -0.5f) b[14] = 1f
        if (s.hatX > 0.5f) b[15] = 1f
        if (b[8] == 1f && b[9] == 1f) {
            b[8] = 0f
            b[9] = 0f
            b[16] = 1f
        }
        val o = JSONObject()
        for (i in b.indices) o.put(
            "btn$i",
            if (i == 6 || i == 7) {
                b[i].toDouble()
            } else if (b[i] > 0f) {
                1
            } else {
                0
            },
        )
        o.put("axes0", JSONObject().put("x", s.lx.toDouble()).put("y", s.ly.toDouble()))
        o.put("axes1", JSONObject().put("x", s.rx.toDouble()).put("y", s.ry.toDouble()))
        return o
    }

    fun released(o: JSONObject): JSONObject {
        val out = JSONObject()
        for (k in o.keys()) out.put(k, if (o.get(k) is JSONObject) JSONObject().put("x", 0).put("y", 0) else 0)
        return out
    }
}

class GamepadLoop(
    private val send: (String) -> Boolean,
    private val toMenu: () -> Boolean,
    private val onHold: () -> Unit,
) {
    companion object {
        const val POLL_MS = 4L
        const val REPEAT_MS = 100L
        const val START_HOLD_MS = 1000L
        const val START_TAP_MS = 80L
    }

    private val state = PadState()
    private val thread = HandlerThread("pc-pad").also { it.start() }
    private val handler = Handler(thread.looper)
    private var last = ""
    private var lastAt = 0L
    private var seq = 0
    private var startSince = -1L
    private var startFired = false
    private var startHome = false
    private var tapUntil = 0L

    // handoffFilter: buttons held when the menu gives the pad back stay let go until released.
    private var wasMenu = false
    private var muted = HashSet<String>()

    @Volatile private var running = true

    init {
        handler.post(::tick)
    }

    fun stop() {
        running = false
        thread.quitSafely()
    }

    // resend: a new channel has not seen any state yet.
    fun resend() = handler.post { last = "" }

    fun onKey(e: KeyEvent): Boolean {
        val i = PadMap.button(e.keyCode) ?: return false
        if (!PadMap.isPad(e.device) && i !in 12..15) return false
        val v = if (e.action == KeyEvent.ACTION_DOWN) 1f else 0f
        synchronized(state) { state.buttons[i] = v }
        return true
    }

    fun onMotion(e: MotionEvent): Boolean {
        if (!PadMap.isPad(e.device) || e.action != MotionEvent.ACTION_MOVE) return false
        synchronized(state) {
            state.lx = e.getAxisValue(MotionEvent.AXIS_X)
            state.ly = e.getAxisValue(MotionEvent.AXIS_Y)
            state.rx = e.getAxisValue(MotionEvent.AXIS_Z)
            state.ry = e.getAxisValue(MotionEvent.AXIS_RZ)
            state.hatX = e.getAxisValue(MotionEvent.AXIS_HAT_X)
            state.hatY = e.getAxisValue(MotionEvent.AXIS_HAT_Y)
            state.buttons[6] = maxOf(e.getAxisValue(MotionEvent.AXIS_LTRIGGER), e.getAxisValue(MotionEvent.AXIS_BRAKE))
            state.buttons[7] = maxOf(e.getAxisValue(MotionEvent.AXIS_RTRIGGER), e.getAxisValue(MotionEvent.AXIS_GAS))
        }
        return true
    }

    private fun tick() {
        if (!running) return
        handler.postDelayed(::tick, POLL_MS)
        val s = synchronized(state) { state.copy() }
        val at = SystemClock.uptimeMillis()
        val start = s.buttons[9] > 0f
        if (start && s.buttons[8] > 0f) startHome = true
        if (!start) {
            if (startSince >= 0 && !startFired && !startHome) tapUntil = at + START_TAP_MS
            startSince = -1
            startFired = false
            startHome = false
        } else if (!startHome) {
            if (startSince < 0) startSince = at
            if (!startFired && at - startSince >= START_HOLD_MS) {
                startFired = true
                onHold()
            }
        }
        if (start && !startHome) s.buttons[9] = 0f
        if (at < tapUntil) s.buttons[9] = 1f
        var o = PadMap.wire(s)
        if (toMenu()) {
            wasMenu = true
            o = PadMap.released(o)
        } else {
            if (wasMenu) {
                wasMenu = false
                muted = o.keys().asSequence().filter { o.get(it) is Number && o.getDouble(it) != 0.0 }.toHashSet()
            }
            for (k in muted.toList()) if (o.getDouble(k) == 0.0) muted.remove(k) else o.put(k, 0)
        }
        val serialized = o.toString()
        if (serialized == last && at - lastAt < REPEAT_MS) return
        if (send(o.put("seq", seq + 1).toString())) {
            seq++
            last = serialized
            lastAt = at
        }
    }
}

// Rumble from the station (as in the site's play/rumble.ts): late by half the round trip, that much is cut
// off; later than RUMBLE_LATE_MOST_MS it is not played.
object Rumble {
    const val RUMBLE_LATE_MOST_MS = 150
    private const val RUMBLE_LEAST_MS = 20

    fun length(
        ms: Double,
        lateMs: Double,
    ): Long {
        if (lateMs > RUMBLE_LATE_MOST_MS) return 0
        val left = ms - lateMs
        return if (left < RUMBLE_LEAST_MS) 0 else Math.round(left)
    }

    private fun deviceVibrator(dev: android.view.InputDevice): android.os.Vibrator? =
        if (android.os.Build.VERSION.SDK_INT >= 31) {
            dev.vibratorManager.defaultVibrator
        } else {
            @Suppress("DEPRECATION")
            dev.vibrator
        }

    fun play(
        raw: String,
        rttMs: Double?,
    ) {
        if (!raw.contains("\"rumble\"")) return
        val msg = runCatching { JSONObject(raw) }.getOrNull() ?: return
        if (msg.optString("type") != "rumble") return
        val pad = PadMap.playerPad() ?: return
        val vib = deviceVibrator(pad) ?: return
        if (!vib.hasVibrator()) return
        val ms = msg.optDouble("ms", 0.0)
        if (ms <= 0) {
            vib.cancel()
            return
        }
        val duration = length(ms, (rttMs ?: 0.0) / 2)
        if (duration == 0L) return
        // One motor on the TV's API: the stronger of the two.
        val power = maxOf(msg.optDouble("strong", 0.0), msg.optDouble("weak", 0.0)).coerceIn(0.0, 1.0)
        val amp = (power * 255).toInt()
        if (amp == 0) {
            vib.cancel()
            return
        }
        vib.vibrate(VibrationEffect.createOneShot(duration, amp))
    }
}
