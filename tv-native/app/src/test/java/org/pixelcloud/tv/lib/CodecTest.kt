package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Test

class CodecTest {
    @Test fun theAppAsksForH265First() {
        assertEquals("H265", PLAY_CODEC)
    }
}
