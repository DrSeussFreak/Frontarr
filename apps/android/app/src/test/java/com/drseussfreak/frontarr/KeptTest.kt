package com.drseussfreak.frontarr

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class KeptTest {
    @Test fun watchedAndLeftAreWorkedOutAsTheServerDoes() {
        assertEquals(true to 0, keptSeen("movie", 2, 0, 0))
        assertEquals(false to 0, keptSeen("episode", 0, 0, 0))
        assertEquals(false to 2, keptSeen("show", 0, 3, 1))
        assertEquals(true to 0, keptSeen("season", 0, 3, 3))
        assertEquals(false to 0, keptSeen("show", 5, 0, 0)) // nothing in it yet isn't "watched"
        assertEquals(true to 0, keptSeen("show", 0, 2, 5)) // more seen than there are never counts below zero
    }

    @Test fun aLibraryIsOrderedByTitleUnlessTheCopyKnowsBetter() {
        assertTrue(keptOrder("", false).startsWith("sort,"))
        assertTrue(keptOrder("title", true).startsWith("sort DESC,"))
        assertTrue(keptOrder("added", true).startsWith("addedAt DESC,sort,"))
        assertTrue(keptOrder("year", false).startsWith("year,sort,"))
        assertTrue(keptOrder("random", true).startsWith("random(),"))
        assertTrue(keptOrder("imdb", true).startsWith("sort,")) // not kept on the phone: by title, and not backwards
    }

    @Test fun whatIsTypedIsSearchedForAsItIs() {
        assertEquals("100\\% wool\\_y", keptLike("100% wool_y"))
        assertEquals("back\\\\slash", keptLike("back\\slash"))
    }

    @Test fun withNoServerOnlyWhatCanBeReadIsOffered() {
        val me = JSONObject().put("signedIn", true).put("name", "Ana").put("server", "Home").put("owner", true).put("live", true).put("backtrackarr", true)
            .put("prefs", JSONObject().put("posters", 150))
            .put("sections", JSONArray().put(JSONObject().put("id", "1").put("kind", "movie").put("type", "movie")).put(JSONObject().put("id", "4").put("kind", "photo").put("type", "photo")))
        val k = keptMe(me)
        assertTrue(k.optBoolean("signedIn")); assertTrue(k.optBoolean("kept"))
        assertFalse(k.optBoolean("owner")); assertFalse(k.optBoolean("live")); assertFalse(k.optBoolean("backtrackarr"))
        assertEquals(listOf("1"), k.list("sections").map { it.s("id") })
        assertEquals(150, k.optJSONObject("prefs")!!.optInt("posters"))
        assertTrue(me.optBoolean("owner")) // the answer itself is left as it was
    }

    @Test fun theCopyBelongsToOnePersonOnOneServer() {
        val a = JSONObject().put("name", "Ana").put("server", "Home")
        assertEquals(keptWho(a), keptWho(JSONObject(a.toString())))
        assertNotEquals(keptWho(a), keptWho(JSONObject().put("name", "Ben").put("server", "Home")))
        assertNotEquals(keptWho(a), keptWho(JSONObject().put("name", "Ana").put("server", "Cabin")))
    }

    @Test fun onlyAFewChangesMayWaitForTheServer() {
        fun j(s: String) = org.json.JSONObject(s)
        assertTrue(laterWaits("POST", "watched/12", j("""{"watched":true}""")))
        assertTrue(laterWaits("POST", "rate/12", j("""{"rating":8}""")))
        assertTrue(laterWaits("POST", "prefs", j("""{"theme":"forest"}""")))
        assertTrue(laterWaits("POST", "progress", j("""{"key":"12","state":"stopped","time":5}""")))
        assertFalse(laterWaits("POST", "progress", j("""{"key":"12","state":"playing","time":5}"""))) // nothing is playing any more by then
        assertFalse(laterWaits("POST", "progress", j("""{"live":"/livetv/1","state":"stopped"}""")))
        assertTrue(laterWaits("POST", "list/5/edit", j("""{"op":"add","keys":["3"]}""")))
        assertTrue(laterWaits("POST", "list/5/edit", j("""{"op":"remove","item":{"key":"3","nth":0}}""")))
        assertFalse(laterWaits("POST", "list/5/edit", j("""{"op":"delete"}""")))
        assertFalse(laterWaits("POST", "logout", null))
        assertFalse(laterWaits("POST", "watched/", null))
        assertFalse(laterWaits("DELETE", "list/5", null))
        assertFalse(laterWaits("GET", "home", null))
    }

    @Test fun settingsGoOneByOne() {
        val was = org.json.JSONObject("""{"theme":"plum","posters":150,"old":true,"home":{"rows":{}}}""")
        val now = org.json.JSONObject("""{"theme":"forest","posters":150,"home":{"rows":{}},"new":1}""")
        assertEquals(listOf("new", "old", "theme"), laterPrefs(was, now).map { it.first })
        assertEquals(null, laterPrefs(was, now).first { it.first == "old" }.second)
        assertEquals("forest", laterPrefs(was, now).first { it.first == "theme" }.second)
        assertTrue(laterPrefs(was, was).isEmpty())
    }

    @Test fun aListEditedHere() {
        fun j(s: String) = org.json.JSONObject(s)
        assertEquals(listOf("1", "2", "3"), laterList(listOf("1", "2"), j("""{"op":"add","keys":["3"]}""")))
        assertEquals(listOf("1", "2", "3"), laterList(listOf("1", "2"), j("""{"op":"add","keys":["2","3"],"once":true}""")))
        assertEquals(listOf("1", "2", "1"), laterList(listOf("1", "2", "2", "1"), j("""{"op":"remove","item":{"key":"2","nth":1}}""")))
        assertEquals(listOf("2", "1"), laterList(listOf("1", "2", "1"), j("""{"op":"remove","item":{"key":"1","nth":0}}""")))
        assertEquals(listOf("1"), laterList(listOf("1"), j("""{"op":"rename","name":"x"}""")))
    }

    @Test fun catchingUpByItselfIsSeldomUnlessSomethingWaits() {
        val hour = 60 * 60_000L; val now = 1_800_000_000_000L
        assertFalse(keptDue(now, now - 10 * 60_000L, 0, hour)) // ten minutes ago: not yet
        assertTrue(keptDue(now, now - hour, 0, hour))
        assertTrue(keptDue(now, now - 3 * hour, 0, hour)) // closed for hours
        assertTrue(keptDue(now, now - 60_000L, 2, hour)) // changes made here are waiting: at once
        assertTrue(keptDue(now, 0, 0, hour)) // never yet
        assertTrue(keptDue(now, now + hour, 0, hour)) // the clock was set back
    }
}
