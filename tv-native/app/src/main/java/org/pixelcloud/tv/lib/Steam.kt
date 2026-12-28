package org.pixelcloud.tv.lib

import org.pixelcloud.tv.model.Game
import org.pixelcloud.tv.model.Mode
import org.pixelcloud.tv.model.SteamLibrary
import java.text.DateFormat
import java.util.Date
import java.util.Locale

// frontend/src/entities/game/model/steam.ts: whether the player may start a game, and if not, why. In the circle
// mode every game is open. In the steam mode a game is the player's when their linked Steam account owns
// it; when Steam did not answer, the Steam client decides at the start.
enum class PlayState { OPEN, OWNED, NOT_OWNED, UNLINKED, HIDDEN, UNKNOWN }

fun playState(
    game: Game,
    mode: Mode,
    steam: SteamLibrary? = null,
): PlayState =
    when {
        mode != Mode.STEAM -> PlayState.OPEN
        steam == null || !steam.linked -> PlayState.UNLINKED
        steam.unavailable -> PlayState.UNKNOWN
        !steam.visible -> PlayState.HIDDEN
        game.id in steam.ownedGameIds -> PlayState.OWNED
        else -> PlayState.NOT_OWNED
    }

// A game the player can press Play on; an unknown one too, for Steam checks it itself.
fun canPlay(state: PlayState) = state == PlayState.OPEN || state == PlayState.OWNED || state == PlayState.UNKNOWN

// When Steam was last asked, in ms, or null.
fun refreshedAt(steam: SteamLibrary?): Long? = steam?.refreshedAt?.takeIf { it > 0 }?.let { it * 1000 }

// "5 min ago" and the like, for the line under the library.
fun ago(
    whenMs: Long,
    nowMs: Long = System.currentTimeMillis(),
): String {
    val minutes = maxOf(0, Math.round((nowMs - whenMs) / 60000.0))
    if (minutes < 1) return "just now"
    if (minutes < 60) return "$minutes min ago"
    val hours = Math.round(minutes / 60.0)
    return if (hours < 24) "$hours h ago" else DateFormat.getDateInstance(DateFormat.SHORT, Locale.ENGLISH).format(Date(whenMs))
}
