package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Test

class PanelSizeTest {
    @Test fun aTvIsItsPanelNotItsMode() {
        // Android knows one mode, 1920x1080; the panel is in sys.display-size (read via adb).
        assertEquals(3840 to 2160, panelSize(1920, 1080, listOf("3840x2160", "")))
    }

    @Test fun aModeLargerThanTheProperty() {
        assertEquals(2560 to 1440, panelSize(2560, 1440, listOf("1920x1080")))
    }

    @Test fun noPropertyOrABrokenOneKeepsTheMode() {
        assertEquals(1920 to 1080, panelSize(1920, 1080, listOf("", "abc", "3840x", "0x0")))
    }

    @Test fun theVendorPropertyCounts() {
        assertEquals(3840 to 2160, panelSize(1920, 1080, listOf("", "3840x2160")))
    }

    @Test fun autoSendsThePanel() {
        assertEquals(3840 to 2160, screenToSend(3840, 2160, "auto"))
    }

    @Test fun theChoiceOf1080pSendsNoMore() {
        assertEquals(1920 to 1080, screenToSend(3840, 2160, "1080"))
        assertEquals(1280 to 720, screenToSend(1280, 720, "1080"))
    }
}
