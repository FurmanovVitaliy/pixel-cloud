package org.pixelcloud.tv.lib

import org.pixelcloud.tv.model.Game
import java.text.Collator
import java.util.Locale

// frontend/src/entities/game/model/library.ts: the library's search, filters and order; the list is small, so the app does it.

enum class SortKey(val key: String, val label: String) {
    NAME("name", "Name"),
    RATING("rating", "Rating"),
    RELEASE("release", "Newest"),
    ;

    companion object {
        fun of(key: String?): SortKey? = entries.firstOrNull { it.key == key }
    }
}

val SORTS = SortKey.entries.toList()

// The site sorts by String.localeCompare; an English collator orders the same way.
private val collator: Collator = Collator.getInstance(Locale.ENGLISH)

fun genresOf(games: List<Game>): List<String> = games.flatMap { it.genres }.distinct().sortedWith(collator)

// The release years the library spans, newest first.
fun yearsOf(games: List<Game>): List<Int> = games.map { it.releaseDate }.filter { it > 0 }.distinct().sortedDescending()

data class Filters(
    val query: String = "",
    // A game shows when it has any of the genres; none picked shows every genre.
    val genres: List<String> = emptyList(),
    // Inclusive bounds of the release year; a game without a year drops out once either is set.
    val from: Int? = null,
    val to: Int? = null,
    // A game shows when its star count is any of these; a game without a rating drops out once any is picked.
    val stars: List<Int> = emptyList(),
)

// The star counts a game can have, best first, as the filter lists them.
val STAR_COUNTS = listOf(5, 4, 3, 2, 1)

// starsOf turns the 0–100 rating into one to five stars: five from 80 (a product choice), one more every
// 20 below; null when the game has no rating.
fun starsOf(g: Game): Int? = if (g.rating > 0) minOf(5, Math.floor(g.rating / 20).toInt() + 1) else null

fun filterGames(
    games: List<Game>,
    f: Filters,
    sort: SortKey,
): List<Game> {
    val q = f.query.trim().lowercase()
    val found =
        games.filter { g ->
            val year = g.releaseDate
            (q.isEmpty() || g.name.lowercase().contains(q)) &&
                (f.genres.isEmpty() || g.genres.any { it in f.genres }) &&
                (f.from == null || (year > 0 && year >= f.from)) &&
                (f.to == null || (year > 0 && year <= f.to)) &&
                (f.stars.isEmpty() || (starsOf(g) ?: 0) in f.stars)
        }
    // Ties fall back to the name: the hub's order varies between fetches, and a poll would reshuffle the grid.
    val byName = Comparator<Game> { a, b -> collator.compare(a.name, b.name) }
    val by: Comparator<Game> =
        when (sort) {
            SortKey.NAME -> byName
            SortKey.RATING -> compareByDescending<Game> { it.rating }.then(byName)
            SortKey.RELEASE -> compareByDescending<Game> { it.releaseDate }.then(byName)
        }
    return found.sortedWith(by)
}

// IGDB age ratings come as "unknown" when absent.
fun ageTag(g: Game): String? = g.ageRating.takeIf { it.isNotEmpty() && it != "unknown" }
