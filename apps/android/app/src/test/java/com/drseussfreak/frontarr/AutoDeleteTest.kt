package com.drseussfreak.frontarr

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

// Auto-delete is set in Frontarr and kept by BackTrackarr. What the app shows and says has to be what
// BackTrackarr holds, read back after each save: not what was tapped.
class AutoDeleteTest {
    private fun rule(on: Boolean, users: List<String>, wait: Int = 60, whole: Boolean? = null, keep: Int? = null) =
        JSONObject().put("instance", "sonarr").put("arr_id", 7).put("enabled", on).put("users", JSONArray(users)).put("wait_minutes", wait).apply { if (whole != null) put("whole_series", whole); if (keep != null) put("keep_last", keep) }

    // The switch was moved but Save wasn't tapped: before 0.2.54 nothing said that this isn't set yet.
    @Test fun aSwitchMovedIsNotSavedYet() {
        val held = rule(false, listOf())
        assertFalse(autoDeleteUnsaved(held, on = false, users = listOf(), wait = 60, whole = null, keep = null))
        assertTrue(autoDeleteUnsaved(held, on = true, users = listOf(), wait = 60, whole = null, keep = null))
        assertTrue(autoDeleteUnsaved(held, on = false, users = listOf("Dana"), wait = 60, whole = null, keep = null))
        assertTrue(autoDeleteUnsaved(held, on = false, users = listOf(), wait = 120, whole = null, keep = null))
    }

    @Test fun theOrderOfPeopleDoesNotMatter() {
        assertFalse(autoDeleteUnsaved(rule(true, listOf("Dana", "Sam")), on = true, users = listOf("Sam", "Dana"), wait = 60, whole = null, keep = null))
    }

    @Test fun aShowAlsoHasWholeShowAndNewestToKeep() {
        val held = rule(true, listOf("Dana"), whole = false, keep = 2)
        assertFalse(autoDeleteUnsaved(held, true, listOf("Dana"), 60, whole = false, keep = 2))
        assertTrue(autoDeleteUnsaved(held, true, listOf("Dana"), 60, whole = true, keep = 2))
        assertTrue(autoDeleteUnsaved(held, true, listOf("Dana"), 60, whole = false, keep = 0))
    }

    @Test fun itsRuleIsFoundAmongSeveralCopies() {
        val info = JSONObject().put("rules", JSONArray(listOf(rule(false, listOf()).put("instance", "sonarr_4k"), rule(true, listOf("Dana")))))
        assertTrue(autoDeleteRuleOf(info, "sonarr", 7)!!.optBoolean("enabled"))
        assertFalse(autoDeleteRuleOf(info, "sonarr_4k", 7)!!.optBoolean("enabled"))
        assertNull(autoDeleteRuleOf(info, "sonarr", 8)); assertNull(autoDeleteRuleOf(null, "sonarr", 7))
    }

    @Test fun whatWasTakenIsSaidAsBefore() {
        assertEquals("Auto-delete on for A Show", autoDeleteSaid("A Show", rule(true, listOf("Dana")), rule(true, listOf("Dana"))))
        assertEquals("Auto-delete off for A Show", autoDeleteSaid("A Show", rule(false, listOf("Dana")), rule(false, listOf("Dana"))))
        assertEquals("Auto-delete on for A Show, and the whole show goes when it is finished", autoDeleteSaid("A Show", rule(true, listOf("Dana"), whole = true), rule(true, listOf("Dana"), whole = true)))
    }

    // BackTrackarr leaves out people it doesn't know, without a word. Before 0.2.54 the app still showed them ticked.
    @Test fun someoneBackTrackarrLeftOutIsNamed() {
        val said = autoDeleteSaid("A Show", rule(true, listOf("Dana", "sam")), rule(true, listOf("Dana"))) { if (it == "sam") "Sam" else it }
        assertTrue(said, said.startsWith("Auto-delete on for A Show. ")); assertTrue(said, "doesn’t know Sam" in said); assertTrue(said, "that person was left out" in said)
    }

    // The message follows what BackTrackarr holds, not what was sent.
    @Test fun whatItHoldsIsSaidNotWhatWasSent() {
        val said = autoDeleteSaid("A Show", rule(true, listOf("Dana")), rule(false, listOf("Dana")))
        assertTrue(said, said.startsWith("Auto-delete off for A Show. ")); assertTrue(said, "did not turn it on" in said)
        assertTrue("another wait" in autoDeleteSaid("A Show", rule(true, listOf("Dana"), wait = 30), rule(true, listOf("Dana"), wait = 60)))
    }

    @Test fun savedButNotReadBackSaysSo() {
        val said = autoDeleteSaid("A Show", rule(true, listOf("Dana")), null)
        assertTrue(said, "couldn’t be read back" in said); assertFalse(said, said.startsWith("Auto-delete on"))
    }
}
