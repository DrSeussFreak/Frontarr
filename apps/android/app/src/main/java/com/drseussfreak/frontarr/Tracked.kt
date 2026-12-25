package com.drseussfreak.frontarr

import android.os.Build
import android.provider.Settings
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import org.json.JSONArray
import java.util.UUID

/**
 * Tells the server what this phone has downloaded, so the owner can see who
 * has what, and deletes what the owner (or the person, from another device)
 * removed. It checks when the app opens, when it comes back, when the
 * connection comes back, every 15 minutes while it is open, and soon after
 * any download starts, ends or is deleted. Offline, it simply tries later.
 * When the app is closed, Checkin does the same about every 15 minutes.
 */
object Tracked {
    private val lock = Mutex()
    private var soonJob: Job? = null
    private var loop: Job? = null

    /** Set when the owner has turned downloads off for this person. */
    var stopped by mutableStateOf("")
        private set
    /** Titles the owner removed from this phone, to say so once on Downloads. Kept until seen, as the app may have been closed. */
    var removed by mutableStateOf(listOf<String>())
        private set
    fun seenRemoved() { removed = listOf(); keepRemoved() }
    // Kept for each person apart: what the owner took from one person's downloads is not told to the next.
    private var whose = ""
    private fun slot(who: String) = "ownerRemoved:" + downloadsTag(who)
    private fun read(k: String) = runCatching { JSONArray(Api.prefs.getString(k, "[]")).let { a -> (0 until a.length()).map { a.getString(it) } } }.getOrDefault(listOf())
    private fun keepRemoved() { if (whose.isNotEmpty()) Api.prefs.edit().putString(slot(whose), JSONArray(removed).toString()).apply() }
    /** Whose downloads show now (Downloads.person). A note from before notes had a person goes, once, with the downloads from then. */
    fun person(who: String) {
        whose = who; stopped = ""
        if (who.isEmpty()) { removed = listOf(); return }
        val old = read("ownerRemoved")
        removed = (read(slot(who)) + old).distinct()
        if (old.isNotEmpty()) { keepRemoved(); Api.prefs.edit().remove("ownerRemoved").apply() }
    }

    private val device: String
        get() = Api.prefs.getString("deviceId", null) ?: UUID.randomUUID().toString().also { Api.prefs.edit().putString("deviceId", it).apply() }

    fun deviceName(): String {
        val c = runCatching { Downloads.context() }.getOrNull()
        val own = c?.let { runCatching { Settings.Global.getString(it.contentResolver, Settings.Global.DEVICE_NAME) }.getOrNull() }
        val model = listOf(Build.MANUFACTURER.replaceFirstChar { it.uppercase() }, Build.MODEL).distinct().joinToString(" ")
        return own?.takeIf { it.isNotBlank() } ?: model
    }

    /** Checks now and every 15 minutes while the app is open. */
    fun start() {
        if (loop?.isActive == true) return
        Checkin.schedule(Downloads.context())
        loop = Api.scope.launch { while (true) { check(); delay(15 * 60 * 1000L) } }
    }

    /** Checks in a moment, once, however many changes come together. */
    fun soon() {
        soonJob?.cancel()
        soonJob = Api.scope.launch { delay(2000); check() }
    }

    /** Sends the whole list; deletes what the server says to, then says so. */
    suspend fun check() {
        // Only a known, signed-in person's own list is sent: never one person's downloads under another's sign-in.
        if (Api.server.isEmpty() || !Downloads.opened || !Downloads.settled) return
        lock.withLock {
            repeat(2) {
                val who = Downloads.person
                val list = JSONArray(Downloads.items.values.map { d ->
                    val status = when { d.optBoolean("failed") -> "failed"; d.optBoolean("done") -> "done"; else -> "downloading" }
                    obj("key" to d.s("key"), "title" to d.s("name").ifEmpty { d.s("title") }, "size" to (if (d.optBoolean("done")) d.optLong("size") else d.optLong("expect")),
                        "converted" to d.optBoolean("converted"), "status" to status, "started" to d.optLong("added") / 1000)
                })
                val r = runCatching { Api.post("offline/sync", obj("device" to obj("id" to device, "name" to deviceName(), "app" to "android"), "full" to true, "items" to list)) }.getOrNull() ?: return
                if (who != Downloads.person || !Downloads.settled) return // someone else signed in while the server was asked
                stopped = if (r.optBoolean("allowed", true)) "" else r.optString("message").ifEmpty { "Downloads are turned off for you." }
                val gone = r.optJSONArray("remove")?.let { a -> (0 until a.length()).map { a.getString(it) } }.orEmpty().filter { Downloads.has(it) }
                if (gone.isEmpty()) return
                removed = (removed + gone.map { k -> Downloads.items[k]?.s("title").orEmpty() }.filter { it.isNotEmpty() }).distinct() // once each, however often it came back and went
                keepRemoved()
                gone.forEach { Downloads.delete(it, quiet = true) }
                // and round again, to say they're gone
            }
        }
    }
}
