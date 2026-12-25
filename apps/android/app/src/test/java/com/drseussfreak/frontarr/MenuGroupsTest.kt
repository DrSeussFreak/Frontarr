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
        var sv = M.placed(items, listOf(), mapOf(), listOf(), true, "lib3", "lib1", false)!!
        assertEquals(listOf("lib3", "lib1"), groups(M.layout(items, sv.order, listOf(), true))["movies"])
        assertEquals(mapOf<String, String>(), sv.into)
        sv = M.placed(items, sv.order, sv.into, listOf(), true, "live", "dvr", true)!!
        assertEquals(listOf("dvr", "live"), groups(M.layout(items, sv.order, listOf(), true))["live"])
        assertEquals(listOf("watchlist", "fixed", "smart", "collection"), groups(M.layout(items, sv.order, listOf(), true))["lists"])
    }

    @Test fun an_entry_goes_into_another_group_and_stays() {
        var sv = M.placed(items, listOf(), mapOf(), listOf(), true, "lib1", "lib2", true)!!
        var g = groups(M.layout(items, sv.order, listOf(), true, into = sv.into))
        assertEquals(listOf("lib2", "lib1"), g["tv"]); assertEquals(listOf("lib3"), g["movies"]); assertEquals(mapOf("lib1" to "tv"), sv.into)
        sv = M.sent(items, sv.order, sv.into, listOf(), true, "dvr", "photos")!!
        assertEquals(listOf("dvr"), groups(M.layout(items, sv.order, listOf(), true, into = sv.into))["photos"])
        sv = M.placed(items, sv.order, sv.into, listOf(), true, "lib1", "lib3", false)!!
        assertEquals(mapOf("dvr" to "photos"), sv.into)
        assertEquals(listOf("lib1", "lib3"), groups(M.layout(items, sv.order, listOf(), true, into = sv.into))["movies"])
        assertNull(M.placed(items, listOf(), mapOf(), listOf(), true, "home", "lib1", true))
        assertNull(M.placed(items, listOf(), mapOf(), listOf(), true, "lib1", "settings", false))
        assertNull(M.sent(items, listOf(), mapOf(), listOf(), true, "search", "tv"))
        assertNull(M.sent(items, listOf(), mapOf(), listOf(), true, "lib1", "nowhere"))
        val l = M.layout(items, listOf(), listOf(), true, into = mapOf("lib1" to "tv", "dvr" to "photos", "activity" to "yours", "home" to "tv", "lib2" to "gone"))
        assertEquals(items.map { it.id }.sorted(), (l.top + l.groups.flatMap { it.items } + l.bottom).sorted())
        assertEquals(listOf("home", "search"), l.top)
        assertTrue(M.layout(items, listOf(), listOf(), false, into = mapOf("activity" to "yours")).all.none { it.first == "activity" })
    }

    @Test fun the_groups_themselves_move() {
        fun names(gs: List<String>) = M.layout(items, listOf(), listOf(), true, groups = gs).groups.map { it.id }.take(3)
        assertEquals(listOf("movies", "tv", "live"), names(listOf()))
        var gs = M.groupMoved(listOf(), "tv", "movies", false)!!
        assertEquals(listOf("tv", "movies", "live"), names(gs)); assertEquals(M.GROUPS.size, gs.size)
        gs = M.groupMoved(gs, "manage", "tv", true)!!
        assertEquals(listOf("tv", "manage", "movies"), names(gs))
        assertNull(M.groupMoved(listOf(), "tv", "tv", true)); assertNull(M.groupMoved(listOf(), "tv", "top", true))
        assertEquals(listOf("music", "movies", "tv"), M.groupOrder(listOf("music", "music", "gone")).take(3))
        assertEquals(M.layout(items, listOf(), listOf(), true), M.layout(items, listOf(), listOf(), true, into = mapOf(), groups = listOf()))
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
