package org.pixelcloud.tv.lib

// playErrorText turns a failed POST /play into words for the player, as usePlaySession.ts — bindError.
// status 0 is a failure without an answer of the gateway.
fun playErrorText(
    status: Int,
    serviceCode: String,
): String =
    when {
        // The steam mode's refusals, told apart by the hub's codes. Steam is linked on the site only:
        // the TV's account page has no link.
        serviceCode == "API-021" -> "Link your Steam account on $SITE_HOST, on the account page, to play."
        serviceCode == "API-022" -> "Your Steam profile hides your games. Set “Game details” to Public on Steam, then try again."
        serviceCode == "API-023" -> "Your Steam account does not own this game."
        // The host PC is still downloading its Steam client: the next try may work.
        serviceCode == "API-024" -> "The server is getting Steam ready. Try again in a few minutes."
        status == 401 -> "Your login has expired. Log in again."
        status == 403 -> "This account cannot play right now."
        status == 404 -> "This game is no longer in the library."
        // One session per player: the other game ends 5 minutes after its page is left.
        serviceCode == "API-018" -> "You are still in another game. Leave it, or wait 5 minutes for it to end."
        // 503: every PC with the game is off or busy.
        status == 503 -> "Every server with this game is busy or offline. Try again in a few minutes."
        else -> "The game could not be started. Try again in a moment."
    }
