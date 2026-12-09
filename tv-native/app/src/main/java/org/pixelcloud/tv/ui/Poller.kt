package org.pixelcloud.tv.ui

import android.os.Handler
import android.os.Looper
import kotlin.concurrent.thread

// Poller asks again every periodMs while a screen is in sight (REFRESH_MS of the site's play/currentPlay.ts):
// start() in onResume, stop() in onPause. The work runs off the main thread, one run at a time.
class Poller(private val periodMs: Long = 30_000, private val work: () -> Unit) {
    private val handler = Handler(Looper.getMainLooper())

    @Volatile private var running = false

    @Volatile private var busy = false

    private val tick =
        object : Runnable {
            override fun run() {
                if (!running) return
                if (!busy) {
                    busy = true
                    thread {
                        try {
                            work()
                        } finally {
                            busy = false
                        }
                    }
                }
                handler.postDelayed(this, periodMs)
            }
        }

    // immediate is the first ask. A screen that just fetched on its own passes false and waits one period.
    fun start(immediate: Boolean = true) {
        if (running) return
        running = true
        if (immediate) handler.post(tick) else handler.postDelayed(tick, periodMs)
    }

    fun stop() {
        running = false
        handler.removeCallbacks(tick)
    }
}
