package org.pixelcloud.tv.lib

// The player's badges, as frontend/src/pages/account/ui/PlayerStats.tsx has them: the name and the
// progress unit of each, and the pixel emblem of each (a 12×12 grid, '#' ember, 'c' cut in the
// ground's colour, '.' empty). Pure Kotlin: the drawing is the TV's own (ui/BadgeEmblem).

// The name and the unit of a badge's progress ("10 h played" counts hours).
data class BadgeMeta(val name: String, val unit: String)

// The known badges (PlayerStats.tsx — BADGES): the id the hub sends, its name and the unit of
// its progress. An id without a meta reads as its own id, as the site does.
val BADGES: Map<String, BadgeMeta> =
    mapOf(
        "first-session" to BadgeMeta("First session", ""),
        "player-10h" to BadgeMeta("10 h played", "h"),
        "player-100h" to BadgeMeta("100 h played", "h"),
        "host-10h" to BadgeMeta("10 h hosted", "h"),
        "host-100h" to BadgeMeta("100 h hosted", "h"),
        "first-guest" to BadgeMeta("First guest", ""),
        "guests-5" to BadgeMeta("Five guests", ""),
    )

// The meta of a badge, or its own id as the name when the hub sends one the site does not know.
fun badgeMeta(id: String): BadgeMeta = BADGES[id] ?: BadgeMeta(id, "")

// The coin, the emblem of a badge without one of its own (PlayerStats.tsx — COIN).
val COIN: List<String> =
    listOf(
        "....####....",
        "..########..",
        ".#####c####.",
        ".###ccccc##.",
        "###c########",
        "###c########",
        "###c########",
        "###c########",
        ".###ccccc##.",
        ".#####c####.",
        "..########..",
        "....####....",
    )

// Each badge's emblem, drawn like the coin (PlayerStats.tsx — EMBLEMS).
val EMBLEMS: Map<String, List<String>> =
    mapOf(
        // A coin with the play sign.
        "first-session" to
            listOf(
                "....####....",
                "..########..",
                ".####c#####.",
                ".####cc####.",
                "#####ccc####",
                "#####cccc###",
                "#####cccc###",
                "#####ccc####",
                ".####cc####.",
                ".####c#####.",
                "..########..",
                "....####....",
            ),
        // A clock.
        "player-10h" to
            listOf(
                "....####....",
                "..########..",
                ".#####c####.",
                ".#####c####.",
                "######c#####",
                "######c#####",
                "######cccc##",
                "############",
                ".##########.",
                ".##########.",
                "..########..",
                "....####....",
            ),
        // A cup.
        "player-100h" to
            listOf(
                "..########..",
                "##.######.##",
                "#..######..#",
                "#..##cc##..#",
                "##.######.##",
                "...######...",
                "....####....",
                ".....##.....",
                ".....##.....",
                "....####....",
                "...######...",
                "...######...",
            ),
        // A house.
        "host-10h" to
            listOf(
                ".....##.....",
                "....####....",
                "...######...",
                "..########..",
                ".##########.",
                "############",
                ".##########.",
                ".##########.",
                ".####cc####.",
                ".####cc####.",
                ".####cc####.",
                ".####cc####.",
            ),
        // A castle.
        "host-100h" to
            listOf(
                "##.##..##.##",
                "##.##..##.##",
                "############",
                "############",
                ".##########.",
                ".###c##c###.",
                ".##########.",
                ".##########.",
                ".####cc####.",
                ".###cccc###.",
                ".###cccc###.",
                ".###cccc###.",
            ),
        // A player.
        "first-guest" to
            listOf(
                "....####....",
                "...######...",
                "...######...",
                "...######...",
                "....####....",
                "............",
                "..########..",
                ".##########.",
                "############",
                "############",
                "############",
                "############",
            ),
        // Two players.
        "guests-5" to
            listOf(
                ".###....###.",
                "#####..#####",
                "#####..#####",
                "#####..#####",
                ".###....###.",
                "............",
                ".####..####.",
                "#####..#####",
                "#####..#####",
                "#####..#####",
                "#####..#####",
                "#####..#####",
            ),
    )

// The emblem of a badge: its own grid, or the coin when the hub sends a badge without one.
fun emblemOf(id: String): List<String> = EMBLEMS[id] ?: COIN
