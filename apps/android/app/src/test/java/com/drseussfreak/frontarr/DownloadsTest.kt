package com.drseussfreak.frontarr

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

// A download belongs to the person who made it. Before 0.2.68 it belonged to the phone, so a child
// switched in saw, and could play, films Plex doesn't give that child.
class DownloadsTest {
    private fun me(name: String, server: String = "Home", locked: Boolean = false) = JSONObject().put("signedIn", true).put("name", name).put("server", if (locked) "" else server).put("locked", locked)
    private fun d(key: String, owner: String = "", size: Long = 100, done: Boolean = true) = JSONObject().put("key", key).put("title", "Film $key").put("done", done).put("size", size).apply { if (owner.isNotEmpty()) put("owner", owner) }
    private val dana = keptWho(me("Dana")); private val sam = keptWho(me("Sam"))

    @Test fun eachPersonSeesOnlyTheirOwn() {
        val all = listOf(d("1", dana), d("2", dana), d("3", sam))
        assertEquals(setOf("1", "2"), downloadsOf(all, dana).keys)
        assertEquals(setOf("3"), downloadsOf(all, sam).keys)
        assertTrue(downloadsOf(all, keptWho(me("Robin"))).isEmpty())
    }

    @Test fun signedOutSeesNobodys() {
        val all = listOf(d("1", dana), d("2")) // one of them from before downloads had owners
        assertTrue(downloadsOf(all, "").isEmpty())
        assertEquals("", downloadsPerson(dana, JSONObject().put("signedIn", false)))
    }

    @Test fun twoPeopleCanKeepTheSameFilm() {
        val all = listOf(d("1", dana, size = 10), d("1", sam, size = 20))
        assertEquals(10, downloadsOf(all, dana)["1"]!!.optLong("size"))
        assertEquals(20, downloadsOf(all, sam)["1"]!!.optLong("size"))
        assertNotEquals(downloadsTag(dana), downloadsTag(sam)) // and their files are in folders apart
    }

    @Test fun theSameNameOnAnotherServerIsSomeoneElse() {
        assertTrue(downloadsOf(listOf(d("1", dana)), keptWho(me("Dana", server = "Cabin"))).isEmpty())
    }

    @Test fun olderDownloadsGoToWhoeverIsSignedInOnce() {
        val all = listOf(d("1"), d("2"), d("3", sam))
        val first = downloadsClaimed(all, dana)
        assertEquals(setOf("1", "2"), downloadsOf(first, dana).keys)
        assertEquals(setOf("3"), downloadsOf(first, sam).keys)
        // The next person gets none of them: nothing is left without an owner.
        assertSame(first, downloadsClaimed(first, sam))
        assertEquals(setOf("3"), downloadsOf(first, sam).keys)
        // Nobody signed in: they wait.
        assertSame(all, downloadsClaimed(all, ""))
    }

    @Test fun savingOnePersonsListLeavesTheOthersAlone() {
        val all = listOf(d("1", dana), d("3", sam))
        val after = downloadsWith(all, dana, listOf()) // Dana deleted hers
        assertEquals(1, after.size); assertEquals(sam, downloadOwner(after[0]))
        val more = downloadsWith(after, dana, listOf(d("7", dana)))
        assertEquals(setOf("7"), downloadsOf(more, dana).keys); assertEquals(setOf("3"), downloadsOf(more, sam).keys)
    }

    @Test fun othersTakeRoomButAreNotNamed() {
        val all = listOf(d("1", dana, size = 10), d("3", sam, size = 20), d("4", sam, size = 5), d("5", sam, size = 999, done = false))
        assertEquals(25, downloadsOthers(all, dana)); assertEquals(10, downloadsOthers(all, sam))
    }

    @Test fun whoShowsFollowsTheServer() {
        assertEquals(dana, downloadsPerson("", me("Dana")))
        assertEquals(sam, downloadsPerson(dana, me("Sam")))
        // Locked, the server leaves its own name out: still the same person.
        assertEquals(dana, downloadsPerson(dana, me("Dana", locked = true)))
        // Locked as someone else: nobody's until it is opened.
        assertEquals("", downloadsPerson(dana, me("Sam", locked = true)))
    }

    @Test fun aFolderNameTellsNothing() {
        val t = downloadsTag(dana)
        assertEquals(16, t.length); assertTrue(t.all { it in "0123456789abcdef" }); assertFalse("Dana" in t)
        assertEquals(t, downloadsTag(dana))
    }

    // A rename in Plex changes the name and not the number: the downloads follow the person.
    private val n7 = downloadsId(me("Dana").put("id", 7)); private val n9 = downloadsId(me("Sam").put("id", 9)); private val dee = keptWho(me("Dee"))
    private fun owners(l: List<JSONObject>) = l.map { it.optString("owner") to it.optString("ownerId") }

    @Test fun aNumberOnlyWhenTheServerGivesOne() {
        assertEquals("", downloadsId(me("Dana")))
        assertEquals("", downloadsId(me("Dana", locked = true).put("id", 7)))
        assertNotEquals(n7, n9)
    }

    @Test fun aRenamedPersonKeepsTheirDownloads() {
        val stamped = downloadsFollowed(listOf(d("1", dana), d("2", sam)), dana, n7)
        assertEquals(listOf(dana to n7, sam to ""), owners(stamped))
        val renamed = downloadsFollowed(stamped, dee, n7)
        assertEquals(listOf(dee to n7, sam to ""), owners(renamed))
        assertEquals(setOf("1"), downloadsOf(renamed, dee).keys)
        assertSame(renamed, downloadsFollowed(renamed, dee, n7))
    }

    @Test fun someoneElseTakingTheNameGetsNoneOfThem() {
        val stamped = downloadsFollowed(listOf(d("1", dana)), dana, n7)
        val taken = downloadsFollowed(stamped, dana, n9) // another person is called Dana now
        assertTrue(downloadsOf(taken, dana).isEmpty())
        assertEquals(setOf("1"), downloadsOf(downloadsFollowed(taken, dee, n7), dee).keys)
    }

    @Test fun aServerTooOldToGiveNumbersChangesNothing() {
        val all = listOf(d("1", dana))
        assertSame(all, downloadsFollowed(all, dana, ""))
    }
}
