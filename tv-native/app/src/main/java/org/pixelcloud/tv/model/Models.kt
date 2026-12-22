package org.pixelcloud.tv.model

import org.json.JSONArray
import org.json.JSONObject

// Shapes of the gateway's JSON, as frontend/src/shared/api/types.ts has them. grpc-gateway leaves out a field at
// its zero value (false, 0, "", an enum's first value, an empty list) and sends int64 as a string.

data class User(
    val email: String,
    val username: String,
    val avatarUrl: String,
    val role: String,
    // The linked Steam account (SteamID64); empty when none.
    val steamId: String,
    val emailVerified: Boolean,
)

data class AuthSession(
    val sessionId: String,
    val country: String,
    val device: String,
    val appName: String,
    val status: String,
    val createdAt: String,
    val lastActivity: String,
)

data class Game(
    val id: String,
    val name: String,
    val url: String = "",
    val posterUrl: String = "",
    val platform: String = "",
    val rating: Double = 0.0,
    val summary: String = "",
    val trailers: List<String> = emptyList(),
    val screenshots: List<String> = emptyList(),
    val genres: List<String> = emptyList(),
    // The release year; 0 when unknown.
    val releaseDate: Int = 0,
    val ageRating: String = "",
    val publisher: String = "",
    val developer: String = "",
    // The Steam app id, in the steam mode only; 0 when none.
    val steamAppId: Long = 0,
)

// The system's one mode: circle — every game is open to every player; steam — a player plays
// the games their own Steam account owns.
enum class Mode { CIRCLE, STEAM }

data class SteamLibrary(
    val linked: Boolean,
    val visible: Boolean,
    val ownedGameIds: List<String>,
    // Unix seconds; 0 when Steam was never asked.
    val refreshedAt: Long,
    val unavailable: Boolean,
)

data class Catalog(val games: List<Game>, val mode: Mode, val steam: SteamLibrary?)

data class GameAccess(val game: Game, val mode: Mode, val steam: SteamLibrary?)

data class Badge(val id: String, val progress: Long, val goal: Long, val earned: Boolean, val reward: Long)

data class LastPlay(val gameId: String, val playedMs: Long, val endedAtMs: Long)

// The player's own stats and points. Times are in milliseconds.
data class PlayerStats(
    val playedMs: Long,
    val hostedMs: Long,
    val sessions: Long,
    val favoriteGameId: String,
    val last: LastPlay?,
    val guests: Long,
    val points: Long,
    val badges: List<Badge>,
)

private fun strings(a: JSONArray?): List<String> = if (a == null) emptyList() else (0 until a.length()).map { a.optString(it) }

private fun objects(a: JSONArray?): List<JSONObject> =
    if (a == null) {
        emptyList()
    } else {
        (0 until a.length()).mapNotNull {
            a.optJSONObject(it)
        }
    }

// int64 comes as a string, a small one may come as a number.
private fun JSONObject.long(key: String): Long = opt(key)?.toString()?.toLongOrNull() ?: 0

fun parseUser(o: JSONObject) =
    User(
        email = o.optString("email"),
        username = o.optString("username"),
        avatarUrl = o.optString("avatarUrl"),
        role = o.optString("role", "USER").ifEmpty { "USER" },
        steamId = o.optString("steamId"),
        emailVerified = o.optBoolean("emailVerified"),
    )

fun parseSession(o: JSONObject) =
    AuthSession(
        sessionId = o.optString("sessionId"),
        country = o.optString("country"),
        device = o.optString("device"),
        appName = o.optString("appName"),
        status = o.optString("status"),
        createdAt = o.optString("createdAt"),
        lastActivity = o.optString("lastActivity"),
    )

fun parseGame(o: JSONObject) =
    Game(
        id = o.optString("id"),
        name = o.optString("name"),
        url = o.optString("url"),
        posterUrl = o.optString("posterUrl"),
        platform = o.optString("platform"),
        rating = o.optDouble("rating", 0.0).takeUnless { it.isNaN() } ?: 0.0,
        summary = o.optString("summary"),
        trailers = strings(o.optJSONArray("trailers")),
        screenshots = strings(o.optJSONArray("screenshots")),
        genres = strings(o.optJSONArray("genres")),
        releaseDate = o.long("releaseDate").toInt(),
        ageRating = o.optString("ageRating"),
        publisher = o.optString("publisher"),
        developer = o.optString("developer"),
        steamAppId = o.long("steamAppId"),
    )

// No mode is the circle mode: grpc-gateway leaves out an enum at its zero value.
fun parseMode(v: String?): Mode = if (v == "MODE_STEAM") Mode.STEAM else Mode.CIRCLE

fun parseSteam(o: JSONObject?): SteamLibrary? =
    o?.let {
        SteamLibrary(
            linked = it.optBoolean("linked"),
            visible = it.optBoolean("visible"),
            ownedGameIds = strings(it.optJSONArray("ownedGameIds")),
            refreshedAt = it.long("refreshedAt"),
            unavailable = it.optBoolean("unavailable"),
        )
    }

fun parseCatalog(o: JSONObject) =
    Catalog(
        games = objects(o.optJSONArray("games")).map(::parseGame),
        mode = parseMode(o.optString("mode")),
        steam = parseSteam(o.optJSONObject("steam")),
    )

fun parseGameAccess(o: JSONObject) =
    GameAccess(
        game = parseGame(o.optJSONObject("game") ?: JSONObject()),
        mode = parseMode(o.optString("mode")),
        steam = parseSteam(o.optJSONObject("steam")),
    )

fun parseStats(o: JSONObject) =
    PlayerStats(
        playedMs = o.long("playedMs"),
        hostedMs = o.long("hostedMs"),
        sessions = o.long("sessions"),
        favoriteGameId = o.optString("favoriteGameId"),
        last =
            o.optJSONObject("last")?.takeIf { it.optString("gameId").isNotEmpty() }?.let {
                LastPlay(it.optString("gameId"), it.long("playedMs"), it.long("endedAtMs"))
            },
        guests = o.long("guests"),
        points = o.long("points"),
        badges =
            objects(o.optJSONArray("badges")).map {
                Badge(it.optString("id"), it.long("progress"), it.long("goal"), it.optBoolean("earned"), it.long("reward"))
            },
    )
