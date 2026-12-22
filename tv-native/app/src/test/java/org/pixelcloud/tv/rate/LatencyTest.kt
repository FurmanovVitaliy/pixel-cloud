package org.pixelcloud.tv.rate

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test

// The cases of frontend/src/features/play/rate/latency.test.ts the TV has: applyLatency is the browser's receivers, not libwebrtc's.
class LatencyTest {
    @Test fun tellsTheStationTheBufferToPin() {
        val parsed = JSONObject(latencyMessage(30))
        assertEquals("latency", parsed.getString("type"))
        assertEquals("fast", parsed.getString("mode"))
        assertEquals(30, parsed.getInt("ms"))
    }

    @Test fun pins30MsOnAnEvenPathOrWhatTheAddressAsksFor() {
        assertEquals(30, bufferMs("", 40.0))
        assertEquals(30, bufferMs("", 40.0, 5.0))
        assertEquals(20, bufferMs("?buffer=20", 40.0, 200.0))
        assertEquals(30, bufferMs("?buffer=junk", 40.0))
    }

    @Test fun holdsTheFramesThatComeLateWithinWhat120MsLeaves() {
        // 35 ms of spread, up to the next ten: 40; on a path that loses packets a margin for resends: 50.
        assertEquals(40, bufferMs("", 44.0, 35.0))
        assertEquals(50, bufferMs("", 44.0, 35.0, lossy = true))
        // 4G gaps of 200 ms (measured): 120 - 7 station - 22 half the round trip - 10 decoder - 8
        // display leaves 73: 70.
        assertEquals(70, bufferMs("", 44.0, 200.0))
        // A far path keeps 30 at least.
        assertEquals(30, bufferMs("", 200.0, 200.0))
    }

    @Test fun keepsThePlayersOwnNetworkWithinBudget() {
        // On a home Wi-Fi: 70-90 ms of buffer took the delay from 31 to 86 ms.
        assertEquals(30, bufferMs("", 10.0, 200.0, lan = true))
        assertEquals(60, bufferMs("", 10.0, 200.0, last = 70, lan = true)) // down a step a second from what it was
    }

    @Test fun goesBackDownAStepASecondOnceTheGapsAreGone() {
        assertEquals(60, bufferMs("", 44.0, 0.0, last = 70))
        assertEquals(70, bufferMs("", 44.0, 200.0, last = 30)) // up at once
    }
}
