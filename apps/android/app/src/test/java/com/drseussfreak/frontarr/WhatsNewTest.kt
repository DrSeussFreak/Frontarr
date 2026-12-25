package com.drseussfreak.frontarr

import org.junit.Assert.*
import org.junit.Test

class WhatsNewTest {
    @Test fun theCardIsForThisRelease() {
        assertEquals("Set WhatsNew.VERSION and rewrite its items for this release", BuildConfig.VERSION_NAME, WhatsNew.VERSION)
        assertTrue(WhatsNew.ITEMS.size in 1..6)
        for (i in WhatsNew.ITEMS) assertTrue(i.isNotBlank() && i.endsWith("."))
    }

    @Test fun aFreshInstallIsToldNothing() { assertEquals(WhatsNew.After.FRESH, WhatsNew.after(null, fresh = true)) }

    @Test fun anUpdateShowsItOnce() {
        // Releases before the card never saved what was seen.
        assertEquals(WhatsNew.After.SHOW, WhatsNew.after(null, fresh = false))
        assertEquals(WhatsNew.After.SHOW, WhatsNew.after("0.2.49", fresh = false, version = "0.2.50"))
        assertEquals(WhatsNew.After.QUIET, WhatsNew.after("0.2.50", fresh = false, version = "0.2.50"))
    }

    @Test fun onceClosedItStaysClosedEvenIfTheInstallLooksFresh() { assertEquals(WhatsNew.After.QUIET, WhatsNew.after(WhatsNew.VERSION, fresh = true)) }

    @Test fun theNextReleaseShowsItAgain() { assertEquals(WhatsNew.After.SHOW, WhatsNew.after("0.2.50", fresh = false, version = "0.2.51")) }
}
