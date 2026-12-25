package com.drseussfreak.frontarr

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class TvRowsTest {
    private fun card(key: String, type: String, title: String, vararg more: Pair<String, Any>) = JSONObject().put("key", key).put("type", type).put("title", title).also { o -> more.forEach { o.put(it.first, it.second) } }
    private fun row(title: String, vararg cards: JSONObject) = JSONObject().put("title", title).put("cards", JSONArray(cards.toList()))

    @Test fun homeRowsBecomeTheTvsRows() {
        val home = JSONObject().put("rows", JSONArray(listOf(
            row("Continue watching", card("1", "movie", "Heat", "year" to 1995, "offset" to 600000L, "duration" to 6000000L, "thumb" to "/library/metadata/1/thumb/9"),
                card("2", "episode", "Pilot", "show" to "Lost", "season" to 1, "episode" to 1, "showThumb" to "/library/metadata/20/thumb/1", "thumb" to "/library/metadata/2/thumb/1")),
            row("Up next", card("3", "episode", "Tabula Rasa", "show" to "Lost", "season" to 1, "episode" to 3), card("1", "movie", "Heat")),
            row("Continue listening", card("9", "track", "Song")),
            row("Recently added films", card("4", "movie", "Alien", "year" to 1979), card("1", "movie", "Heat"), card("5", "album", "An album")),
            row("Recently added TV", card("6", "show", "Dark")))))
        val (next, own) = TvRows.plan(home)
        assertEquals(listOf("1", "2", "3"), next.map { it.key })
        assertEquals(listOf(TvRows.CONTINUE, TvRows.CONTINUE, TvRows.NEXT), next.map { it.kind })
        assertEquals("Lost", next[1].title); assertEquals("S1 E1 · Pilot", next[1].text); assertEquals("/library/metadata/20/thumb/1", next[1].picture)
        assertEquals(600000L, next[0].at); assertTrue(next[0].play)
        // Nothing twice, and no music on the TV's rows.
        assertEquals(listOf("4", "6"), own.map { it.key })
        assertFalse(own[1].play); assertEquals("1979", own[0].text)
    }

    @Test fun nothingWhenLockedOrEmpty() {
        val (next, own) = TvRows.plan(JSONObject())
        assertTrue(next.isEmpty()); assertTrue(own.isEmpty())
    }

    @Test fun theRowIsCappedAndTheMarkFollowsProgress() {
        val many = (1..50).map { card("$it", "movie", "Film $it") }.toTypedArray()
        val (_, own) = TvRows.plan(JSONObject().put("rows", JSONArray(listOf(row("Films", *many)))))
        assertEquals(20, own.size)
        fun mark(at: Long) = TvRows.plan(JSONObject().put("rows", JSONArray(listOf(row("Continue watching", card("1", "movie", "Heat", "offset" to at)))))).first[0].mark
        assertEquals(mark(600000), mark(610000)); assertNotEquals(mark(600000), mark(720000))
    }

    @Test fun onlyPlexPicturesAreHandedOut() {
        assertTrue(Art.allowed("/library/metadata/1/thumb/9")); assertTrue(Art.allowed("s1_/library/metadata/3/thumb/1"))
        for (p in listOf("https://evil.example/a.png", "/library/../api/me", "/api/home", "", "/library/" + "a".repeat(400), "s1_https://x/library/")) assertFalse(p, Art.allowed(p))
    }
}
