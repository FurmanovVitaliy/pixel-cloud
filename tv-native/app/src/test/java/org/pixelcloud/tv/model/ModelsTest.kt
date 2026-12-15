package org.pixelcloud.tv.model

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ModelsTest {
    @Test fun aFullGame() {
        val g =
            parseGame(
                JSONObject(
                    """{"id":"a","name":"Valheim","posterUrl":"//img/t_thumb/p.jpg","rating":86.5,
            "summary":"Vikings","trailers":["t"],"screenshots":["s1","s2"],"genres":["RPG","Indie"],"releaseDate":2021,
            "ageRating":"PEGI 12","publisher":"Coffee Stain","developer":"Iron Gate","steamAppId":"892970"}""",
                ),
            )
        assertEquals("Valheim", g.name)
        assertEquals(86.5, g.rating, 0.0)
        assertEquals(listOf("s1", "s2"), g.screenshots)
        assertEquals(listOf("RPG", "Indie"), g.genres)
        assertEquals(2021, g.releaseDate)
        assertEquals(892970L, g.steamAppId)
    }

    @Test fun aGameOfOnlyItsIdAndName() {
        val g = parseGame(JSONObject("""{"id":"a","name":"X"}"""))
        assertEquals(0.0, g.rating, 0.0)
        assertTrue(g.genres.isEmpty())
        assertTrue(g.screenshots.isEmpty())
        assertEquals(0, g.releaseDate)
        assertEquals(0L, g.steamAppId)
    }

    @Test fun aCatalogWithoutAModeIsTheCircle() {
        val c = parseCatalog(JSONObject("""{"games":[{"id":"a","name":"X"}]}"""))
        assertEquals(Mode.CIRCLE, c.mode)
        assertEquals(1, c.games.size)
        assertNull(c.steam)
        assertEquals(Mode.STEAM, parseCatalog(JSONObject("""{"mode":"MODE_STEAM"}""")).mode)
        assertTrue(parseCatalog(JSONObject("{}")).games.isEmpty())
    }

    @Test fun aSteamLibraryWithoutOwnedGames() {
        val s = parseSteam(JSONObject("""{"linked":true,"visible":true}"""))!!
        assertTrue(s.ownedGameIds.isEmpty())
        assertEquals(0L, s.refreshedAt)
        assertEquals(1700000000L, parseSteam(JSONObject("""{"refreshedAt":"1700000000"}"""))!!.refreshedAt)
    }

    @Test fun statsWithoutTheLastGameAndWithBadges() {
        val s =
            parseStats(
                JSONObject(
                    """{"playedMs":"3600000","sessions":"2","points":"40",
            "badges":[{"id":"first","progress":"1","goal":"1","earned":true,"reward":"10"},{"id":"host"}]}""",
                ),
            )
        assertEquals(3600000L, s.playedMs)
        assertEquals(0L, s.hostedMs)
        assertNull(s.last)
        assertEquals(2, s.badges.size)
        assertTrue(s.badges[0].earned)
        assertEquals(10L, s.badges[0].reward)
        assertEquals(0L, s.badges[1].goal)
    }

    @Test fun aUserWithoutARoleIsAUser() {
        val u = parseUser(JSONObject("""{"email":"a@b.c","username":"a"}"""))
        assertEquals("USER", u.role)
        assertEquals("", u.steamId)
    }
}
