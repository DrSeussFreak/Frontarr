package com.drseussfreak.frontarr

import org.junit.Assert.*
import org.junit.Test

class WayTest {
    private val home = "http://192.168.1.20:8788"; private val away = "https://frontarr.example.com"

    @Test fun theSignFollowsTheAddressInUse() {
        assertEquals(Way.HOME, Way.of(home, home, away, false))
        assertEquals(Way.AWAY, Way.of(away, home, away, false))
    }

    @Test fun noAnswerIsNoServerWhicheverAddress() {
        assertEquals(Way.NONE, Way.of(home, home, away, true))
        assertEquals(Way.NONE, Way.of(away, home, away, true))
        assertEquals(Way.NONE, Way.of("", "", "", false))
    }

    @Test fun withOneAddressOnlyItIsThatOnesKind() {
        assertEquals(Way.HOME, Way.of(home, home, "", false))
        assertEquals(Way.AWAY, Way.of(away, "", away, false))
        // An address from before the two fields: a web address is away, a plain one is home.
        assertEquals(Way.AWAY, Way.of("https://plex.example.com", "", "", false))
        assertEquals(Way.HOME, Way.of("http://192.168.1.20:8788", "", "", false))
    }

    @Test fun itLooksSoonerWhileNothingAnswers() {
        assertEquals(30_000L, Way.wait(false)); assertEquals(10_000L, Way.wait(true))
        assertTrue(Way.wait(true) < Way.wait(false))
    }

    // The wait used to be chosen before the half minute began: a server that stopped answering one second in
    // was tried again 29 seconds later, with old pages shown meanwhile.
    @Test fun aServerThatJustStoppedIsTriedWithinTenSeconds() {
        val looked = 1_000_000L; val next = looked + Way.wait(false)
        assertFalse(Way.due(looked + 5_000, next, noServer = false))
        assertTrue(Way.due(looked + 30_000, next, noServer = false))
        // It stopped answering meanwhile: a look planned further off than ten seconds is due now.
        assertTrue(Way.due(looked + 5_000, next, noServer = true))
        // A look asked for at once (back at the front) is due.
        assertTrue(Way.due(looked, 0, noServer = false))
    }

    @Test fun everyStateHasItsWords() { for (w in Way.values()) { assertTrue(w.word.isNotBlank()); assertTrue(w.tip.endsWith(".")) } }
}
