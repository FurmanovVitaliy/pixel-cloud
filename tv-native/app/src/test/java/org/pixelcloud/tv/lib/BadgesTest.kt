package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

// The cases of the site's badges (frontend/src/pages/account/ui/PlayerStats.tsx — BADGES, EMBLEMS).
class BadgesTest {
    @Test fun namesTheKnownBadges() {
        assertEquals(BadgeMeta("First session", ""), badgeMeta("first-session"))
        assertEquals(BadgeMeta("10 h played", "h"), badgeMeta("player-10h"))
        assertEquals(BadgeMeta("100 h played", "h"), badgeMeta("player-100h"))
        assertEquals(BadgeMeta("10 h hosted", "h"), badgeMeta("host-10h"))
        assertEquals(BadgeMeta("100 h hosted", "h"), badgeMeta("host-100h"))
        assertEquals(BadgeMeta("First guest", ""), badgeMeta("first-guest"))
        assertEquals(BadgeMeta("Five guests", ""), badgeMeta("guests-5"))
    }

    @Test fun anUnknownBadgeReadsAsItsOwnId() {
        assertEquals(BadgeMeta("new-badge", ""), badgeMeta("new-badge"))
    }

    @Test fun everyEmblemIsTwelveRowsOfTwelve() {
        for ((id, grid) in EMBLEMS) {
            assertEquals("the emblem of $id has twelve rows", 12, grid.size)
            for (row in grid) assertEquals("a row of $id is twelve cells", 12, row.length)
        }
        assertEquals(12, COIN.size)
        for (row in COIN) assertEquals(12, row.length)
    }

    @Test fun aBadgeWithoutAnEmblemGetsTheCoin() {
        assertTrue(EMBLEMS.containsKey("first-session"))
        assertEquals(COIN, emblemOf("a-badge-without-an-emblem"))
        assertEquals(EMBLEMS["first-session"], emblemOf("first-session"))
    }
}
