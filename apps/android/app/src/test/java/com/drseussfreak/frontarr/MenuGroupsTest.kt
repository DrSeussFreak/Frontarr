package com.drseussfreak.frontarr

import org.junit.Assert.*
import org.junit.Test

private typealias E = MenuGroups.Entry

/** The menu's groups (MenuGroups.kt): every entry in one group, an old order loses nothing, owner-only stays owner-only. */
class MenuGroupsTest {
    private val M = MenuGroups
    // What the app builds for an owner with everything connected, in its old flat order.
    private val flat = listOf("home", "search", "downloads", "lib1", "lib2", "lib3", "abs9", "live", "dvr", "foryou", "notices", "requests", "watchlist", "smart", "fixed", "collection", "bt/history", "bt/calendar", "bt/year", "arr", "apps", "checkup", "reports", "together", "remote", "activity", "libraries", "hooks", "year", "settings")
    private val media = mapOf("lib1" to "movie", "lib2" to "show", "lib3" to "movie")
    private val items = flat.map { E(it, media = media[it] ?: "") }
    private fun groups(l: MenuGroups.Layout) = l.groups.associate { it.id to it.items }
    private fun placed(l: MenuGroups.Layout) = l.top + l.groups.flatMap { it.items } + l.bottom

    @Test fun everyEntryLandsInExactlyOneGroup() {
        val l = M.layout(items, listOf(), listOf(), true)
        assertEquals(flat.sorted(), placed(l).sorted())
        assertEquals(flat.size, placed(l).toSet().size)
        assertEquals(listOf("home", "search"), l.top); assertEquals(listOf("settings"), l.bottom)
        assertEquals(listOf("Movies", "TV", "Live TV", "Books", "Playlists", "Discover", "Yours", "Manage"), l.groups.map { it.title })
        assertEquals(listOf("movies", "tv", "music", "books", "photos", "other", "other"), listOf("movie", "show", "artist", "audiobook", "photo", "clip", "").map { M.groupOf(E("lib9", media = it)) })
        assertEquals(listOf("tv", "books"), l.groups.filter { it.single }.map { it.id })
        assertEquals(listOf("movies"), M.layout(items, listOf(), listOf(), true, listOf("tv", "movies")).groups.filter { it.shut }.map { it.id })
        assertEquals(mapOf("movies" to listOf("lib1", "lib3"), "tv" to listOf("lib2"), "live" to listOf("live", "dvr"), "books" to listOf("abs9"), "lists" to listOf("watchlist", "fixed", "smart", "collection"), "discover" to listOf("foryou", "requests"),
            "yours" to listOf("notices", "bt/history", "bt/calendar", "year", "bt/year", "reports", "downloads", "together", "remote"), "manage" to listOf("activity", "arr", "apps", "checkup", "libraries", "hooks")), groups(l))
        for ((g, l2) in M.IN) for (id in l2) assertEquals(id, g, M.groupOf(E(id)))
        assertEquals(listOf("yours", "yours", "manage", "other", "lists", "yours"), listOf("bthistory", "btyear", "libraries", "lib7", "pin:list:4", "something-new").map { M.groupOf(E(it, pin = it.startsWith("pin:"))) })
    }
    @Test fun ownerOnlyEntriesNeverShowForOthers() {
        val l = M.layout(items + E("add") + E("copy"), listOf("activity", "add", "copy", "home"), listOf(), false)
        assertEquals(listOf<String>(), l.all.map { it.first }.filter { it in M.OWNER })
        assertEquals(listOf("movies", "tv", "live", "books", "lists", "discover", "yours"), l.groups.map { it.id })
        assertEquals(listOf("lists"), M.layout(listOf("home", "watchlist", "settings").map { E(it) }, listOf(), listOf(), false).groups.map { it.id })
    }
    @Test fun anOlderSavedOrderStillShowsEveryEntry() {
        val order = listOf("settings", "dvr", "collection", "gone-long-ago", "g:abc", "home", "lib3", "watchlist", "lib1", "search", "checkup", "live")
        val l = M.layout(items + E("g:abc", kind = "group") + E("d:x", kind = "divider"), order, listOf(), true)
        assertEquals(flat.sorted(), placed(l).sorted())
        assertEquals(listOf("home", "search"), l.top); assertEquals(listOf("settings"), l.bottom)
        assertEquals(listOf("lib3", "lib1"), groups(l)["movies"]); assertEquals(listOf("dvr", "live"), groups(l)["live"])
        assertEquals(listOf("collection", "watchlist", "fixed", "smart"), groups(l)["lists"])
        assertEquals("checkup", groups(l).getValue("manage").first())
    }
    @Test fun hiddenEntriesLeaveTheMenuButStayKnown() {
        val l = M.layout(items + E("pin:list:4", pin = true), listOf(), listOf("dvr", "settings", "watchlist", "fixed", "smart", "collection", "pin:list:4"), true)
        assertEquals(listOf("dvr", "watchlist", "fixed", "smart", "collection", "pin:list:4"), l.hidden)
        assertEquals(listOf("settings"), l.bottom); assertFalse(l.groups.any { it.id == "lists" })
        assertEquals("pin:list:4", groups(M.layout(items + E("pin:list:4", pin = true), listOf(), listOf(), true)).getValue("lists").last())
    }
    @Test fun anEntryMovesInsideItsGroupOnly() {
        assertNull(M.moved(items, listOf(), true, "dvr", "watchlist", false))
        assertNull(M.moved(items, listOf(), true, "lib1", "lib2", false))
        var order = M.moved(items, listOf(), true, "lib3", "lib1", false)!!
        assertEquals(listOf("lib3", "lib1"), groups(M.layout(items, order, listOf(), true))["movies"])
        order = M.moved(items, order, true, "live", "dvr", true)!!
        assertEquals(listOf("dvr", "live"), groups(M.layout(items, order, listOf(), true))["live"])
        assertEquals(listOf("watchlist", "fixed", "smart", "collection"), groups(M.layout(items, order, listOf(), true))["lists"])
    }
    @Test fun manageStartsFoldedAndAChangeIsKept() {
        assertEquals(listOf("manage"), M.shutOf(null)); assertEquals(listOf<String>(), M.shutOf(listOf()))
        assertEquals(listOf<String>(), M.folded(M.shutOf(null), "manage")); assertEquals(listOf("manage", "lists"), M.folded(M.shutOf(null), "lists"))
        // What this device kept for itself is carried up once, and only while the server has no folds.
        assertEquals(listOf("lists"), M.carry("[\"lists\"]", false)); assertEquals(null, M.carry("[\"lists\"]", true))
        assertEquals(null, M.carry(null, false)); assertEquals(null, M.carry("not json", false))
        assertTrue(M.layout(items, listOf(), listOf(), true, listOf("manage")).groups.first { it.id == "manage" }.shut)
    }
}
