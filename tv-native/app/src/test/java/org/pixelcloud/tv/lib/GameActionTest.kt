package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class GameActionTest {
    @Test fun ownSessionGoesBackToTheGameWhateverTheState() {
        assertEquals(GameAction.BACK_TO_GAME, gameAction(PlayState.NOT_OWNED, mine = true))
        assertEquals("Back to your game", gameActionText(GameAction.BACK_TO_GAME))
    }

    @Test fun playableStatesPlay() {
        for (s in listOf(PlayState.OPEN, PlayState.OWNED, PlayState.UNKNOWN)) assertEquals(GameAction.PLAY, gameAction(s, false))
        assertEquals("Play now", gameActionText(GameAction.PLAY))
    }

    @Test fun unlinkedSendsToTheSite() {
        assertEquals(GameAction.LINK_ON_SITE, gameAction(PlayState.UNLINKED, false))
        assertEquals("Link Steam on $SITE_HOST to play", gameActionText(GameAction.LINK_ON_SITE))
    }

    @Test fun hiddenNamesThePrivacyPage() {
        assertEquals(GameAction.HIDDEN, gameAction(PlayState.HIDDEN, false))
        assertEquals("Your games are hidden", gameActionText(GameAction.HIDDEN))
        assertEquals("Privacy settings: steamcommunity.com/my/edit/settings", gameActionHint(GameAction.HIDDEN, 0))
    }

    @Test fun notOwnedNamesTheStorePageWhenKnown() {
        assertEquals(GameAction.NOT_OWNED, gameAction(PlayState.NOT_OWNED, false))
        assertEquals("Not owned on Steam", gameActionText(GameAction.NOT_OWNED))
        assertEquals("Steam store: store.steampowered.com/app/440", gameActionHint(GameAction.NOT_OWNED, 440))
        assertNull(gameActionHint(GameAction.NOT_OWNED, 0))
        assertNull(gameActionHint(GameAction.PLAY, 440))
    }
}
