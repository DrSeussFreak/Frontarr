package com.drseussfreak.frontarr

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test

class FreshTextTest {
    private fun lines(j: String) = FreshText.lines(JSONObject(j), 10_000)

    @Test fun says_how_it_stands() {
        assertEquals(listOf("Not refreshed from here yet."), lines("""{"running":false,"finished":0}"""))
        assertEquals(listOf("Libraries (2 of 5)…"), lines("""{"running":true,"step":"Libraries","done":2,"total":5}"""))
        assertEquals(listOf("Last refreshed just now.", "29 titles in your copy. 1 new, 0 gone."), lines("""{"finished":9990,"titles":29,"added":1}"""))
        assertEquals(listOf("Last refreshed 2 hours ago.", "1 title in your copy. Nothing was added or removed.", "BackTrackarr couldn’t be refreshed: update it."),
            lines("""{"finished":2800,"titles":1,"backtrackarr":{"state":"old","message":"BackTrackarr couldn’t be refreshed: update it."}}"""))
        assertEquals("BackTrackarr is reading: archive ← plex running…", lines("""{"finished":9990,"backtrackarr":{"state":"running","jobs":[{"name":"archive ← plex","state":"running"}]}}""").last())
        assertEquals("BackTrackarr is up to date.", lines("""{"finished":9990,"backtrackarr":{"state":"done"}}""").last())
    }

    @Test fun asks_again_only_while_something_runs() {
        assertEquals(1000L, FreshText.wait(JSONObject("""{"running":true}""")))
        assertEquals(5000L, FreshText.wait(JSONObject("""{"backtrackarr":{"state":"running"}}""")))
        assertEquals(0L, FreshText.wait(JSONObject("""{"backtrackarr":{"state":"done"}}""")))
    }
}
