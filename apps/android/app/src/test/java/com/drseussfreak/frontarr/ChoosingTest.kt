package com.drseussfreak.frontarr

import org.junit.Assert.*
import org.junit.Test

/** Ticking titles to add them to a list or edit them together. */
class ChoosingTest {
    private fun film(n: Int) = Chosen("$n", "movie")
    private val other = Chosen("other-7", "movie") // on somebody else's server

    @Test fun ticks() {
        var c = Choosing().tap(film(3))
        assertTrue(c.has("3")); assertEquals(1, c.count)
        c = c.tap(film(3))
        assertFalse(c.has("3")); assertEquals(0, c.count)
    }
    @Test fun eachOnceInOrder() {
        val c = Choosing().tap(film(2)).set(listOf(film(1), film(2), film(3)), true)
        assertEquals(listOf("2", "1", "3"), c.all.map { it.key })
        assertEquals(listOf("2"), c.set(listOf(film(1), film(3), film(9)), false).all.map { it.key })
    }
    @Test fun whatCanBeEdited() {
        assertEquals(Choosing.Editable.Mixed, Choosing().editable)
        val two = Choosing().set(listOf(film(1), film(2)), true)
        assertEquals(Choosing.Editable.Yes(listOf(film(1), film(2)), 0), two.editable)
        assertEquals(Choosing.Editable.Yes(listOf(film(1), film(2)), 1), two.tap(other).editable)
        assertEquals(Choosing.Editable.Mixed, two.tap(Chosen("20", "show")).editable)
        assertEquals(Choosing.Editable.Mixed, Choosing().tap(other).editable)
        val most = Choosing().set((1..500).map(::film), true)
        assertEquals(Choosing.Editable.Yes((1..500).map(::film), 0), most.editable)
        assertEquals(Choosing.Editable.TooMany, most.tap(film(501)).editable)
    }
    @Test fun onlyWhatIsFilledIn() {
        assertEquals(listOf("Drama", "Crime"), namesIn(" Drama, ,Crime ,"))
        assertEquals(mapOf("keys" to listOf("1"), "values" to mapOf("year" to "1994"), "add" to mapOf("genre" to listOf("Drama", "Crime")), "remove" to mapOf<String, Any>()),
            togetherEdit(listOf("1"), mapOf("year" to " 1994 ", "studio" to "  "), mapOf("genre" to "Drama, Crime", "label" to ""), mapOf("label" to " , ")))
        assertNull(togetherEdit(listOf("1"), mapOf("year" to ""), mapOf(), mapOf("genre" to ",")))
    }
    @Test fun whatIsSaid() {
        assertEquals("Added 3 to Rainy days.", addedSaid(3, 0, 3, "Rainy days"))
        assertEquals("Added 2 to Rainy days, 1 was already there.", addedSaid(2, 1, 3, "Rainy days"))
        assertEquals("Added 1 to Rainy days, 2 were already there.", addedSaid(1, 2, 3, "Rainy days"))
        assertEquals("All 3 were already in Rainy days.", addedSaid(0, 3, 3, "Rainy days"))
        assertEquals("It’s already in Rainy days.", addedSaid(0, 1, 1, "Rainy days"))
        assertEquals("Added to Rainy days.", addedSaid(null, 0, 3, "Rainy days"))
    }
}
