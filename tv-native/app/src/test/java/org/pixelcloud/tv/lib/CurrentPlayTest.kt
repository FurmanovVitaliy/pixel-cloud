package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Test
import org.pixelcloud.tv.model.AuthSession

// The case of frontend/src/play/currentPlay.test.ts.
class CurrentPlayTest {
    @Test fun namesTheStateAndTheDeviceTheSessionWasOpenedFrom() {
        val ipad = AuthSession("ipad", "", "Safari on iPad", "", "", "", "")
        val paused = CurrentPlay("g", connected = false, loginSessionId = "ipad")
        assertEquals("Paused · Safari on iPad", playLabel(paused, listOf(ipad), "pc"))
        assertEquals("Playing · Safari on iPad", playLabel(paused.copy(connected = true), listOf(ipad), "pc"))
        assertEquals("Paused here", playLabel(paused, listOf(ipad), "ipad"))
        assertEquals("Paused", playLabel(paused, null, "pc"))
    }
}
