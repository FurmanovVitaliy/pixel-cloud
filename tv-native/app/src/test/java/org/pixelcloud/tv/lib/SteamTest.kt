package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.pixelcloud.tv.model.Game
import org.pixelcloud.tv.model.Mode
import org.pixelcloud.tv.model.SteamLibrary
import java.time.Instant

// The cases of frontend/src/lib/steam.test.ts.
class SteamTest {
    private val game = Game(id = "g1", name = "")

    private fun lib(
        linked: Boolean = true,
        visible: Boolean = true,
        unavailable: Boolean = false,
        owned: List<String> = emptyList(),
        at: Long = 0,
    ) = SteamLibrary(linked, visible, owned, at, unavailable)

    @Test fun opensEveryGameInTheCircleMode() {
        assertEquals(PlayState.OPEN, playState(game, Mode.CIRCLE))
    }

    @Test fun tellsWhyASteamGameIsNotThePlayers() {
        assertEquals(PlayState.UNLINKED, playState(game, Mode.STEAM))
        assertEquals(PlayState.UNLINKED, playState(game, Mode.STEAM, lib(linked = false)))
        assertEquals(PlayState.HIDDEN, playState(game, Mode.STEAM, lib(visible = false)))
        assertEquals(PlayState.NOT_OWNED, playState(game, Mode.STEAM, lib(owned = listOf("other"))))
        assertEquals(PlayState.OWNED, playState(game, Mode.STEAM, lib(owned = listOf("g1"))))
    }

    @Test fun leavesTheGameToSteamWhenSteamDidNotAnswer() {
        val state = playState(game, Mode.STEAM, lib(unavailable = true, visible = false))
        assertEquals(PlayState.UNKNOWN, state)
        assertTrue(canPlay(state))
    }

    @Test fun letsThePlayerPressPlayOnlyOnTheirGames() {
        assertTrue(canPlay(PlayState.OWNED))
        assertTrue(canPlay(PlayState.OPEN))
        assertFalse(canPlay(PlayState.NOT_OWNED))
        assertFalse(canPlay(PlayState.UNLINKED))
        assertFalse(canPlay(PlayState.HIDDEN))
    }

    @Test fun readsTheHubsUnixSeconds() {
        assertEquals(1800000000000L, refreshedAt(lib(at = 1800000000)))
        assertNull(refreshedAt(lib(at = 0)))
        assertNull(refreshedAt(null))
    }

    @Test fun saysHowLongAgo() {
        val now = Instant.parse("2026-11-17T12:00:00Z").toEpochMilli()

        fun at(s: String) = Instant.parse(s).toEpochMilli()
        assertEquals("just now", ago(at("2026-11-17T11:59:40Z"), now))
        assertEquals("12 min ago", ago(at("2026-11-17T11:48:00Z"), now))
        assertEquals("3 h ago", ago(at("2026-11-17T09:00:00Z"), now))
    }
}
