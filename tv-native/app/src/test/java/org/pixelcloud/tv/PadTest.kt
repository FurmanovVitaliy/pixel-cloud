package org.pixelcloud.tv

import org.junit.Assert.assertEquals
import org.junit.Test

// The cases of frontend/src/shared/pad/gamepad.test.ts and rumble.test.ts that do not need a device.
class PadTest {
    @Test fun buttonsAsZeroOneTriggersAsValuesSticksAsAxes() {
        val s =
            PadState().apply {
                buttons[0] = 1f
                buttons[7] = 0.5f
                lx = 0.25f
                ry = -1f
            }
        val o = PadMap.wire(s)
        assertEquals(1, o.getInt("btn0"))
        assertEquals(0, o.getInt("btn1"))
        assertEquals(0.5, o.getDouble("btn7"), 1e-9)
        assertEquals(0.25, o.getJSONObject("axes0").getDouble("x"), 1e-6)
        assertEquals(-1.0, o.getJSONObject("axes1").getDouble("y"), 1e-9)
        assertEquals(0, o.getInt("btn16"))
    }

    @Test fun backAndStartTogetherAreHome() {
        val o =
            PadMap.wire(
                PadState().apply {
                    buttons[8] = 1f
                    buttons[9] = 1f
                },
            )
        assertEquals(0, o.getInt("btn8"))
        assertEquals(0, o.getInt("btn9"))
        assertEquals(1, o.getInt("btn16"))
    }

    @Test fun startAloneIsStart() {
        assertEquals(1, PadMap.wire(PadState().apply { buttons[9] = 1f }).getInt("btn9"))
    }

    @Test fun hatPressesTheDpad() {
        val o =
            PadMap.wire(
                PadState().apply {
                    hatX = -1f
                    hatY = 1f
                },
            )
        assertEquals(1, o.getInt("btn14"))
        assertEquals(1, o.getInt("btn13"))
        assertEquals(0, o.getInt("btn12"))
    }

    @Test fun releasedLetsEverythingGo() {
        val o =
            PadMap.released(
                PadMap.wire(
                    PadState().apply {
                        buttons[0] = 1f
                        lx = 1f
                    },
                ),
            )
        assertEquals(0, o.getInt("btn0"))
        assertEquals(0.0, o.getJSONObject("axes0").getDouble("x"), 0.0)
    }

    @Test fun rumbleCutsTheLatenessOff() {
        assertEquals(160L, Rumble.length(200.0, 40.0))
    }

    @Test fun rumblePlaysNothingTooLateOrTooShort() {
        assertEquals(0L, Rumble.length(500.0, 151.0))
        assertEquals(0L, Rumble.length(50.0, 40.0))
    }
}
