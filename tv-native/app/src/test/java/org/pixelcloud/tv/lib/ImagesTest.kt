package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Test

class ImagesTest {
    @Test fun aProtocolRelativeUrlGetsHttps() {
        assertEquals("https://images.igdb.com/a.jpg", absoluteUrl("//images.igdb.com/a.jpg"))
        assertEquals("https://x/a.jpg", absoluteUrl("https://x/a.jpg"))
    }

    @Test fun theSizeInTheUrlIsReplaced() {
        assertEquals(
            "https://images.igdb.com/igdb/image/upload/t_cover_big/x.jpg",
            sized("//images.igdb.com/igdb/image/upload/t_thumb/x.jpg", "cover_big"),
        )
        assertEquals("https://x/a.jpg", sized("https://x/a.jpg", "cover_big"))
    }

    @Test fun aPictureIsDecodedDownByAPowerOfTwoNotBelowTheAskedSize() {
        assertEquals(4, sampleSize(4000, 3000, 960, 540))
        assertEquals(2, sampleSize(4000, 3000, 1100, 540))

        assertEquals(1, sampleSize(264, 352, 300, 400))
        assertEquals(1, sampleSize(1920, 1080, 1920, 1080))
    }
}
