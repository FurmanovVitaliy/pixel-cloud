package org.pixelcloud.tv.lib

// GamePage.tsx: the page's main button — back to the player's own session, play, link Steam, or locked with
// why. The TV opens no browser, so linking and Steam's pages are named by their address instead of a link.
enum class GameAction { BACK_TO_GAME, PLAY, LINK_ON_SITE, HIDDEN, NOT_OWNED }

fun gameAction(
    state: PlayState,
    mine: Boolean,
): GameAction =
    when {
        mine -> GameAction.BACK_TO_GAME
        canPlay(state) -> GameAction.PLAY
        state == PlayState.UNLINKED -> GameAction.LINK_ON_SITE
        state == PlayState.HIDDEN -> GameAction.HIDDEN
        else -> GameAction.NOT_OWNED
    }

fun gameActionText(a: GameAction): String =
    when (a) {
        GameAction.BACK_TO_GAME -> "Back to your game"
        GameAction.PLAY -> "Play now"
        GameAction.LINK_ON_SITE -> "Link Steam on $SITE_HOST to play"
        GameAction.HIDDEN -> "Your games are hidden"
        GameAction.NOT_OWNED -> "Not owned on Steam"
    }

// The line under a locked button: where on Steam the player sorts it out; null when there is none.
fun gameActionHint(
    a: GameAction,
    steamAppId: Long,
): String? =
    when (a) {
        GameAction.NOT_OWNED -> if (steamAppId > 0) "Steam store: store.steampowered.com/app/$steamAppId" else null
        GameAction.HIDDEN -> "Privacy settings: steamcommunity.com/my/edit/settings"
        else -> null
    }
