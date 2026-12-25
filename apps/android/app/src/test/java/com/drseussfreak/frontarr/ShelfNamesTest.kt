package com.drseussfreak.frontarr

import org.junit.Assert.*
import org.junit.Test

/** What an Audiobookshelf library is called beside the Plex libraries (Api.kt, shelfTitles). */
class ShelfNamesTest {
    private val plex = listOf("Films", "Series", "Audiobooks")

    @Test fun aFreeNameIsKept() {
        assertEquals(listOf("Books", "Podcasts"), shelfTitles(plex, listOf("Books", "Podcasts")))
    }
    @Test fun oneClashIsJustAudiobookshelf() {
        assertEquals(listOf("Audiobookshelf"), shelfTitles(plex, listOf("Audiobooks")))
        assertEquals(listOf("Audiobookshelf", "Podcasts"), shelfTitles(plex, listOf("audiobooks", "Podcasts")))
    }
    @Test fun severalClashesSayWhich() {
        assertEquals(listOf("Audiobookshelf: Audiobooks", "Audiobookshelf: Series", "Podcasts"), shelfTitles(plex, listOf("Audiobooks", "Series", "Podcasts")))
    }
    @Test fun nothingIsEverInBrackets() {
        for (names in listOf(listOf("Audiobooks"), listOf("Audiobooks", "Films"), listOf("Books"))) assertTrue(shelfTitles(plex, names).none { "(" in it })
    }
    @Test fun theBareNameIsNotGivenTwice() {
        assertEquals(listOf("Audiobookshelf: Audiobooks", "Audiobookshelf"), shelfTitles(plex, listOf("Audiobooks", "Audiobookshelf")))
        assertEquals(listOf("Audiobookshelf: Audiobooks"), shelfTitles(plex + "Audiobookshelf", listOf("Audiobooks")))
    }
}
