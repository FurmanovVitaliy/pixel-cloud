package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.pixelcloud.tv.model.Game

// The cases of frontend/src/lib/library.test.ts.
class LibraryTest {
    private fun game(
        name: String,
        rating: Double,
        releaseDate: Int,
        genres: List<String>,
    ) = Game(id = name, name = name, rating = rating, releaseDate = releaseDate, genres = genres)

    private val games =
        listOf(
            game("Witcher", 90.0, 100, listOf("RPG")),
            game("Elden Ring", 95.0, 300, listOf("RPG", "Action")),
            game("Hades", 80.0, 200, listOf("Action")),
        )

    private fun names(
        f: Filters,
        sort: SortKey = SortKey.NAME,
        from: List<Game> = games,
    ) = filterGames(from, f, sort).map { it.name }

    @Test fun searchesFiltersByGenreAndSorts() {
        assertEquals(listOf("Elden Ring"), names(Filters(query = "ring")))
        assertEquals(listOf("Elden Ring", "Hades"), names(Filters(genres = listOf("Action")), SortKey.RATING))
        assertEquals(listOf("Elden Ring", "Hades", "Witcher"), names(Filters(), SortKey.RELEASE))
    }

    @Test fun showsAGameWithAnyOfThePickedGenres() {
        assertEquals(listOf("Elden Ring", "Hades", "Witcher"), names(Filters(genres = listOf("RPG", "Action"))))
        assertEquals(emptyList<String>(), names(Filters(genres = listOf("Strategy"))))
    }

    @Test fun filtersByReleaseYearBoundsIncludedAndDropsGamesWithoutOne() {
        val all = games + game("Unknown", 0.0, 0, listOf("RPG"))
        assertEquals(listOf("Elden Ring", "Hades"), names(Filters(from = 200), from = all))
        assertEquals(listOf("Hades", "Witcher"), names(Filters(to = 200), from = all))
        assertEquals(listOf("Hades"), names(Filters(from = 200, to = 200), from = all))
        assertTrue("Unknown" in names(Filters(), from = all))
    }

    @Test fun listsTheYearsNewestFirstWithoutTheMissingOnes() {
        assertEquals(listOf(300, 200, 100), yearsOf(games + game("Unknown", 0.0, 0, emptyList())))
    }

    @Test fun listsEveryGenreOnce() {
        assertEquals(listOf("Action", "RPG"), genresOf(games))
    }

    @Test fun mapsTheRatingToFiveStarsFiveFrom80NoneWithoutARating() {
        val s = listOf(100, 80, 79, 60, 59, 40, 39, 20, 19, 1, 0).map { starsOf(game("x", it.toDouble(), 0, emptyList())) }
        assertEquals(listOf(5, 5, 4, 4, 3, 3, 2, 2, 1, 1, null), s)
    }

    @Test fun filtersByAnyOfThePickedStarCountsAndDropsGamesWithoutARating() {
        val all = games + game("Unrated", 0.0, 0, listOf("RPG")) + game("Okay", 65.0, 0, emptyList())

        fun pick(stars: List<Int>) = names(Filters(stars = stars), from = all)
        assertEquals(listOf("Elden Ring", "Hades", "Witcher"), pick(listOf(5)))
        assertEquals(listOf("Okay"), pick(listOf(4)))
        assertEquals(listOf("Elden Ring", "Hades", "Okay", "Witcher"), pick(listOf(4, 5)))
        assertEquals(5, pick(emptyList()).size)
    }
}
