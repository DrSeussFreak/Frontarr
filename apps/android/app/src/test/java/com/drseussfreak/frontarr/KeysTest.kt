package com.drseussfreak.frontarr

import android.view.KeyEvent
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class KeysTest {
    private fun key(code: Int, ch: Char = 0.toChar(), ctrl: Boolean = false, alt: Boolean = false, typing: Boolean = false, playing: Boolean = false, bars: Boolean = true, afterG: Boolean = false, keys: Map<String, String> = Keys.standard) =
        Keys.decide(code, ch, ctrl, alt, typing, playing, bars, afterG, keys)

    @Test fun controllerButtonsAreTheRemotesKeys() {
        assertEquals(KeyEvent.KEYCODE_DPAD_CENTER, Keys.asRemote(KeyEvent.KEYCODE_BUTTON_A))
        assertEquals(KeyEvent.KEYCODE_BACK, Keys.asRemote(KeyEvent.KEYCODE_BUTTON_B))
        assertEquals(KeyEvent.KEYCODE_BACK, Keys.asRemote(KeyEvent.KEYCODE_ESCAPE))
        assertEquals(KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE, Keys.asRemote(KeyEvent.KEYCODE_BUTTON_X))
        assertEquals(KeyEvent.KEYCODE_MENU, Keys.asRemote(KeyEvent.KEYCODE_BUTTON_Y))
        assertEquals(KeyEvent.KEYCODE_MEDIA_REWIND, Keys.asRemote(KeyEvent.KEYCODE_BUTTON_L1))
        assertEquals(KeyEvent.KEYCODE_MEDIA_FAST_FORWARD, Keys.asRemote(KeyEvent.KEYCODE_BUTTON_R1))
        assertEquals(KeyEvent.KEYCODE_SEARCH, Keys.asRemote(KeyEvent.KEYCODE_BUTTON_SELECT))
        // The arrows and OK pass through untouched.
        for (k in listOf(KeyEvent.KEYCODE_DPAD_UP, KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_A)) assertEquals(k, Keys.asRemote(k))
    }

    @Test fun theArrowsAndOkAreLeftToThePage() {
        for (k in listOf(KeyEvent.KEYCODE_DPAD_UP, KeyEvent.KEYCODE_DPAD_DOWN, KeyEvent.KEYCODE_DPAD_LEFT, KeyEvent.KEYCODE_DPAD_RIGHT, KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_BACK, KeyEvent.KEYCODE_MENU, KeyEvent.KEYCODE_SPACE))
            assertNull("key $k", key(k))
    }

    @Test fun mediaKeysWorkEverywhere() {
        for (playing in listOf(false, true)) for (typing in listOf(false, true)) {
            assertEquals(Do.PlayPause, key(KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE, playing = playing, typing = typing))
            assertEquals(Do.Rewind, key(KeyEvent.KEYCODE_MEDIA_REWIND, playing = playing, typing = typing))
            assertEquals(Do.Forward, key(KeyEvent.KEYCODE_MEDIA_FAST_FORWARD, playing = playing, typing = typing))
            assertEquals(Do.Next, key(KeyEvent.KEYCODE_MEDIA_NEXT, playing = playing, typing = typing))
            assertEquals(Do.Search, key(KeyEvent.KEYCODE_SEARCH, playing = playing, typing = typing))
        }
    }

    @Test fun lettersAreLeftAloneWhileTyping() {
        for (c in "/?kjlmnpgh") assertNull("$c", key(KeyEvent.KEYCODE_UNKNOWN, c, typing = true))
        for (c in "kjlmnp") assertNull("$c", key(KeyEvent.KEYCODE_UNKNOWN, c, typing = true, playing = true))
        assertEquals(Do.Search, key(KeyEvent.KEYCODE_F, 'f', ctrl = true, typing = true))
    }

    @Test fun browsing() {
        assertEquals(Do.Search, key(KeyEvent.KEYCODE_SLASH, '/'))
        assertEquals(Do.Help, key(KeyEvent.KEYCODE_SLASH, '?'))
        assertEquals(Do.Go, key(KeyEvent.KEYCODE_G, 'g'))
        assertEquals(Do.Home, key(KeyEvent.KEYCODE_H, 'h', afterG = true))
        assertEquals(Do.Live, key(KeyEvent.KEYCODE_L, 'l', afterG = true))
        assertEquals(Do.Recordings, key(KeyEvent.KEYCODE_D, 'd', afterG = true))
        assertEquals(Do.Watchlist, key(KeyEvent.KEYCODE_W, 'w', afterG = true))
        assertEquals(Do.Notices, key(KeyEvent.KEYCODE_N, 'n', afterG = true))
        assertEquals(Do.Settings, key(KeyEvent.KEYCODE_S, 's', afterG = true))
        assertNull(key(KeyEvent.KEYCODE_X, 'x', afterG = true))
        assertEquals(Do.Back, key(KeyEvent.KEYCODE_DPAD_LEFT, alt = true))
        // The player's letters do nothing while browsing.
        for (c in "kjlmnp") assertNull("$c", key(KeyEvent.KEYCODE_UNKNOWN, c))
        assertNull(key(KeyEvent.KEYCODE_F, 'f'))
    }

    @Test fun whileAVideoPlays() {
        assertEquals(Do.PlayPause, key(KeyEvent.KEYCODE_K, 'k', playing = true))
        assertEquals(Do.Rewind, key(KeyEvent.KEYCODE_J, 'j', playing = true))
        assertEquals(Do.Forward, key(KeyEvent.KEYCODE_L, 'l', playing = true))
        assertEquals(Do.Mute, key(KeyEvent.KEYCODE_M, 'm', playing = true))
        assertEquals(Do.Next, key(KeyEvent.KEYCODE_N, 'n', playing = true))
        assertEquals(Do.Previous, key(KeyEvent.KEYCODE_P, 'p', playing = true))
        assertEquals(Do.Help, key(KeyEvent.KEYCODE_SLASH, '?', playing = true))
        assertNull(key(KeyEvent.KEYCODE_SLASH, '/', playing = true))
        assertNull(key(KeyEvent.KEYCODE_G, 'g', playing = true))
        // With the buttons showing, left, right and space belong to the buttons.
        assertNull(key(KeyEvent.KEYCODE_DPAD_LEFT, playing = true, bars = true))
        assertNull(key(KeyEvent.KEYCODE_SPACE, ' ', playing = true, bars = true))
        // With them hidden, they move through the film.
        assertEquals(Do.Rewind, key(KeyEvent.KEYCODE_DPAD_LEFT, playing = true, bars = false))
        assertEquals(Do.Forward, key(KeyEvent.KEYCODE_DPAD_RIGHT, playing = true, bars = false))
        assertEquals(Do.PlayPause, key(KeyEvent.KEYCODE_SPACE, ' ', playing = true, bars = false))
        assertNull(key(KeyEvent.KEYCODE_DPAD_UP, playing = true, bars = false))
    }

    @Test fun yourOwnKeys() {
        val mine = Keys.table(JSONObject().put("search", "s").put("play", "P").put("mute", "").put("next", "ab").put("help", "g").put("unknown", "x"))
        assertEquals("s", mine["search"]); assertEquals("p", mine["play"])
        // Empty, too long, or G (which starts "go to") fall back to the standard key.
        assertEquals("m", mine["mute"]); assertEquals("n", mine["next"]); assertEquals("?", mine["help"])
        assertEquals(Keys.standard.keys, mine.keys)
        assertEquals(Do.Search, key(KeyEvent.KEYCODE_S, 's', keys = mine))
        assertNull(key(KeyEvent.KEYCODE_SLASH, '/', keys = mine))
        assertEquals(Do.PlayPause, key(KeyEvent.KEYCODE_P, 'p', playing = true, keys = mine))
        assertEquals(Keys.standard, Keys.table(null))
    }
}
