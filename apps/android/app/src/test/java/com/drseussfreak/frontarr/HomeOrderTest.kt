package com.drseussfreak.frontarr

import org.junit.Assert.*
import org.junit.Test

/** The order of Home's rows (HomeOrder.kt): every row is listed and moves, a new one too, and what is saved is right. */
class HomeOrderTest {
    private val H = HomeOrder
    private val six = listOf("Continue watching", "Up next", "New movies", "New TV", "New in Audiobooks", "New in Music")
    private val web = listOf("Continue watching", "Up next", "New TV", "New movies", "New in Audiobooks", "New in Music")

    @Test fun nothingSaved() {
        assertEquals(six, H.arranged(six, listOf())); assertEquals(six, H.shown(six, listOf(), listOf()))
        val up = H.moved(six, listOf(), "New TV", -1)
        assertEquals(web, up); assertEquals(web, H.shown(six, up!!, listOf()))
        assertNull(H.moved(six, listOf(), "Continue watching", -1)); assertNull(H.moved(six, listOf(), "New in Music", 1)); assertNull(H.moved(six, listOf(), "Nope", 1))
    }
    @Test fun everyPlace() {
        var o = listOf<String>()
        repeat(5) { o = H.moved(six, o, "New in Music", -1) ?: o }
        assertEquals(listOf("New in Music") + six.dropLast(1), H.arranged(six, o))
        repeat(5) { o = H.moved(six, o, "New in Music", 1) ?: o }
        assertEquals(six, H.arranged(six, o))
    }
    @Test fun aNewRowInAnOlderOrder() {
        val old = listOf("Up next", "Continue watching", "New movies"); val seven = six + "Friday films"
        assertEquals(listOf("Up next", "Continue watching", "New movies", "New TV", "New in Audiobooks", "New in Music", "Friday films"), H.arranged(seven, old))
        assertEquals(listOf("Up next", "Continue watching", "New TV", "New movies", "New in Audiobooks", "New in Music", "Friday films"), H.moved(seven, old, "New TV", -1))
        assertEquals(listOf("Up next", "Continue watching", "New movies", "New TV", "New in Audiobooks", "Friday films", "New in Music"), H.moved(seven, old, "Friday films", -1))
        for (t in seven) for (by in listOf(-1, 1)) H.moved(seven, old, t, by)?.let { assertEquals(seven.sorted(), it.sorted()) }
    }
    @Test fun anOrderFromAnotherApp() {
        assertEquals(web, H.arranged(six, web)); assertEquals(web - "Up next", H.shown(six, web, listOf("Up next")))
    }
    @Test fun hiddenAndAway() {
        // On Home a hidden row is stepped over.
        assertEquals(listOf("Continue watching", "New TV", "Up next", "New movies", "New in Audiobooks", "New in Music"), H.moved(six, listOf(), "New TV", -1, past = listOf("New movies")))
        assertNull(H.moved(six, listOf(), "Up next", -1, past = listOf("Continue watching")))
        // A row that isn't sent just now keeps its place in what is saved, and isn't listed meanwhile.
        val five = six - "Up next"
        assertEquals(listOf("Continue watching", "Up next", "New TV", "New movies", "New in Music", "New in Audiobooks"), H.moved(five, web, "New in Music", -1))
        assertEquals(web - "Up next", H.arranged(five, web))
        assertEquals(1, H.arranged(six + "New TV", listOf("New TV", "New TV")).count { it == "New TV" })
    }
}
