package org.pixelcloud.tv.lib

import org.pixelcloud.tv.model.AuthSession

// The player's own play session, as play/currentPlay.ts has it.
data class CurrentPlay(
    val gameId: String,
    // A device of the player is in the session now; otherwise it is paused.
    val connected: Boolean,
    val loginSessionId: String,
)

// playLabel is how the site names the player's session: whether it runs and on which device — this one,
// or the device auth knows the login by.
fun playLabel(
    play: CurrentPlay,
    sessions: List<AuthSession>?,
    current: String?,
): String {
    val state = if (play.connected) "Playing" else "Paused"
    if (play.loginSessionId.isNotEmpty() && play.loginSessionId == current) return "$state here"
    val device = sessions?.find { it.sessionId == play.loginSessionId }?.device
    return if (!device.isNullOrEmpty()) "$state · $device" else state
}
