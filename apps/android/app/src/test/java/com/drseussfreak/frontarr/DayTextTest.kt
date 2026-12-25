package com.drseussfreak.frontarr

import java.time.LocalDate
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Test

/** The day shown in the connected apps' calendar and Missing lists (Arrs.kt, dayText). */
class DayTextTest {
    private val today = LocalDate.of(2026, 12, 25)
    private fun text(y: Int, m: Int, d: Int) = dayText(LocalDate.of(y, m, d), today, Locale.US)

    @Test fun thisYearHasNoYear() {
        assertEquals("Fri, Mar 6", text(2026, 3, 6))
        assertEquals("Thu, Dec 31", text(2026, 12, 31))
    }
    @Test fun lastYearShowsItsYear() {
        assertEquals("Thu, Mar 6, 2025", text(2025, 3, 6))
    }
    @Test fun nextYearShowsItsYear() {
        assertEquals("Fri, Jan 8, 2027", text(2027, 1, 8))
    }
}
