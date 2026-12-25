package com.drseussfreak.frontarr

import org.junit.Assert.*
import org.junit.Test

class LiveTest {
    private fun due(vararg lines: String, first: Boolean = false) = LiveDue().apply { lines.forEach { add(liveNotice(it)!!, first) } }

    @Test fun onlyNoticesAreRead() {
        assertEquals(LiveNotice("state", listOf("2012", "201", "20")), liveNotice("""data: {"what":"state","keys":["2012","201","20"]}"""))
        assertEquals(LiveNotice("library", section = "2"), liveNotice("""data: {"what":"library","section":"2"}"""))
        assertEquals(LiveNotice("hello"), liveNotice("""data: {"what":"hello"}"""))
        // The line the server writes so proxies keep the connection, the wait it suggests, an empty line, and nonsense.
        for (l in listOf(": still here", "retry: 5000", "", "data: not json", "data: {}", "event: other")) assertNull(l, liveNotice(l))
    }

    @Test fun aPlaceMovedConcernsHomeAndThatTitle() {
        val d = due("""data: {"what":"state","keys":["2012","201","20"]}""")
        assertTrue(d.home); assertEquals(setOf("2012", "201", "20"), d.titles)
        assertFalse(d.everything); assertFalse(d.everyTitle); assertTrue(d.libraries.isEmpty())
    }

    @Test fun manyMovedMeansEveryTitlePage() {
        val d = due("""data: {"what":"state"}""")
        assertTrue(d.home); assertTrue(d.everyTitle); assertFalse(d.everything)
    }

    @Test fun aChangedTitleLeavesHomeAlone() {
        val d = due("""data: {"what":"title","keys":["1"]}""")
        assertFalse(d.home); assertEquals(setOf("1"), d.titles)
    }

    @Test fun newTitlesConcernThatLibraryAndHome() {
        val d = due("""data: {"what":"library","section":"2"}""")
        assertTrue(d.home); assertEquals(setOf("2"), d.libraries); assertTrue(d.titles.isEmpty())
    }

    @Test fun helloAfterAGapAsksForEverythingButNotWhenTheAppJustOpened() {
        assertTrue(due("""data: {"what":"hello"}""", first = true).isEmpty)
        assertTrue(due("""data: {"what":"hello"}""").everything)
        assertTrue(due("""data: {"what":"all"}""").everything)
    }

    @Test fun aWordFromANewerServerDoesNothing() { assertTrue(due("""data: {"what":"later-idea","keys":["1"]}""").isEmpty) }

    @Test fun severalNoticesAreGatheredIntoOneAsking() {
        val d = due("""data: {"what":"state","keys":["3"]}""", """data: {"what":"title","keys":["1"]}""", """data: {"what":"library","section":"1"}""")
        assertEquals(setOf("3", "1"), d.titles); assertEquals(setOf("1"), d.libraries); assertTrue(d.home)
    }

    // Before 0.2.54 only Home and the title's own page heard that something was watched: a library, a list
    // and search results kept their old ticks until the page was left, or the app closed.
    @Test fun somethingWatchedConcernsPagesOfManyTitlesToo() {
        assertTrue(due("""data: {"what":"state","keys":["2012","201","20"]}""").lists)
        assertTrue(due("""data: {"what":"state"}""").lists)
        assertTrue(due("""data: {"what":"library","section":"2"}""").lists)
        // A title's poster or name alone moves no ticks.
        assertFalse(due("""data: {"what":"title","keys":["1"]}""").lists)
        assertFalse(LiveDue().apply { lists = true }.isEmpty)
    }

    // Before 0.2.54 nothing was asked for again unless the server's line said so: with the line held back
    // (a proxy, a server that can't hear Plex) a page stayed as it was until the app was closed.
    @Test fun withoutTheLineEverythingIsAskedForEveryMinute() {
        assertEquals(60_000L, liveEvery(listening = false))
        assertEquals(300_000L, liveEvery(listening = true))
    }

    @Test fun pagesOfManyTitlesAskAtMostEveryTwentySeconds() {
        assertEquals(0L, liveListsWait(now = 100_000, last = 0))
        assertEquals(0L, liveListsWait(now = 100_000, last = 80_000))
        assertEquals(15_000L, liveListsWait(now = 100_000, last = 95_000))
        assertEquals(0L, liveListsWait(now = 100_000, last = 200_000)) // the clock went back
    }

    @Test fun theWaitGrowsToAMinuteAndNoFurther() {
        assertEquals(listOf(1000L, 1000L, 2000L, 4000L, 8000L, 16000L, 32000L, 60000L, 60000L), listOf(0, 1, 2, 3, 4, 5, 6, 7, 50).map(::liveWait))
    }
}
