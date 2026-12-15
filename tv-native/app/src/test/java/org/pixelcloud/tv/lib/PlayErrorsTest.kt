package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Test

class PlayErrorsTest {
    @Test fun steamsRefusalsGoByTheHubsCodeBeforeTheStatus() {
        assertEquals("Link your Steam account on $SITE_HOST, on the account page, to play.", playErrorText(400, "API-021"))
        assertEquals(
            "Your Steam profile hides your games. Set “Game details” to Public on Steam, then try again.",
            playErrorText(400, "API-022"),
        )
        assertEquals("Your Steam account does not own this game.", playErrorText(403, "API-023"))
        assertEquals("The server is getting Steam ready. Try again in a few minutes.", playErrorText(503, "API-024"))
    }

    // The hub refuses a second game with 400 and API-018, never 409.
    @Test fun anotherGameGoesByTheHubsCode() {
        assertEquals("You are still in another game. Leave it, or wait 5 minutes for it to end.", playErrorText(400, "API-018"))
    }

    @Test fun theRestGoByTheStatus() {
        assertEquals("Your login has expired. Log in again.", playErrorText(401, ""))
        assertEquals("This account cannot play right now.", playErrorText(403, ""))
        assertEquals("This game is no longer in the library.", playErrorText(404, ""))
        assertEquals("Every server with this game is busy or offline. Try again in a few minutes.", playErrorText(503, ""))
        assertEquals("The game could not be started. Try again in a moment.", playErrorText(500, ""))
        assertEquals("The game could not be started. Try again in a moment.", playErrorText(0, ""))
    }
}
