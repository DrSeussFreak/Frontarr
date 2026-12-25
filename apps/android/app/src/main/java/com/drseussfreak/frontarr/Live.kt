package com.drseussfreak.frontarr

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.Call
import okhttp3.Request
import org.json.JSONObject
import java.util.concurrent.TimeUnit

// The server says when something changed on Plex, or on another of this
// person's devices, over one line it keeps open (GET /api/events, see live.go
// on the server). Only "this changed" and ids come over it; what is shown is
// asked for the usual way, with the usual sign-in. The line is held only while
// the app is on screen and someone is signed in, and is made again by itself
// with longer and longer waits.
//
// The line is not the only way the pages stay true. Everything shown is asked
// for again when the app comes back to the front, and on a timer: every five
// minutes while the line is open, every minute while it isn't (a proxy that
// holds the line back, a server that can't hear Plex). So nothing shown waits
// for the app to be closed and opened.

/** One line of the server's events. */
data class LiveNotice(val what: String, val keys: List<String> = listOf(), val section: String = "")

/** Reads one line of the stream; null for anything that isn't a notice. */
fun liveNotice(line: String): LiveNotice? {
    if (!line.startsWith("data:")) return null
    val j = runCatching { JSONObject(line.substring(5)) }.getOrNull() ?: return null
    val what = j.optString("what")
    return if (what.isEmpty()) null else LiveNotice(what, j.optJSONArray("keys").strings().filter { it.isNotEmpty() }, if (j.isNull("section")) "" else j.optString("section"))
}

/** What is to be asked for again, gathered from the notices of a moment. */
class LiveDue {
    var home = false; var everything = false; var everyTitle = false
    /** Watched ticks, places or titles moved somewhere: pages of many titles (a library, a list, search results) show those too. */
    var lists = false
    val titles = mutableSetOf<String>(); val libraries = mutableSetOf<String>()
    val isEmpty get() = !home && !lists && !everything && !everyTitle && titles.isEmpty() && libraries.isEmpty()
    /** [first]: the line's opening hello when the app has only just loaded its pages. */
    fun add(n: LiveNotice, first: Boolean = false) {
        when (n.what) {
            "hello" -> if (!first) everything = true // a gap: something may have been missed
            "all" -> everything = true
            "state" -> { home = true; lists = true; if (n.keys.isEmpty()) everyTitle = true else titles += n.keys }
            "title" -> if (n.keys.isEmpty()) everyTitle = true else titles += n.keys
            "library" -> { home = true; lists = true; if (n.section.isEmpty()) everything = true else libraries += n.section } // home: "Recently added" and the like
            // anything else is a newer server's word: nothing to do with it here
        }
    }
}

/** How long everything shown may go without being asked for again: the line usually says sooner; without it, this is all there is. */
fun liveEvery(listening: Boolean): Long = if (listening) 5 * 60_000L else 60_000L

/** How long until pages of many titles may ask again: not over and over while something plays elsewhere. */
fun liveListsWait(now: Long, last: Long, every: Long = 20_000L): Long = if (now < last) 0 else maxOf(0L, every - (now - last))

/** The wait before the next try: 1, 2, 4 … seconds, a minute at most. */
fun liveWait(failures: Int): Long = minOf(60_000L, 1000L shl (failures.coerceIn(1, 10) - 1))

object Live {
    // Pages put these in what they load by, so each asks again only when it is concerned.
    var home by mutableIntStateOf(0); private set
    private val titles = mutableStateMapOf<String, Int>()
    private var everyTitle by mutableIntStateOf(0)
    private val libraries = mutableStateMapOf<String, Int>()
    private var everyLibrary by mutableIntStateOf(0)
    /** Moves when everything shown is to be asked for again: back at the front, the timer, or the line said so. */
    var all by mutableIntStateOf(0); private set
    private var marks by mutableIntStateOf(0)
    fun title(key: String) = (titles[key] ?: 0) + everyTitle
    fun library(id: String) = (libraries[id] ?: 0) + everyLibrary + marks
    /** For pages of many titles: a list, the lists, search results, folders. */
    val lists: Int get() = all + marks
    /** Whether the line is open now. */
    var listening by mutableStateOf(false); private set

    /** The app is on screen. */
    var front = false
        set(v) { val back = v && !field && away; if (!v && field) away = true; field = v; sync(); if (back) cameBack() }
    private var away = false
    /** A film is on screen: nothing under it is asked for again until it ends. */
    var playing = false
    private var line: Job? = null
    private var drawing: Job? = null
    private var due = LiveDue()
    private var greeted = false
    private var lastDraw = 0L
    private var lastAll = System.currentTimeMillis()
    private var lastMarks = 0L
    private var marking: Job? = null
    private var ticking = false
    // The server writes a line every 25 seconds; a minute of silence is a dead connection.
    // Made from the app's own client, so the sign-in goes along as it does everywhere else: in a header, to Frontarr only.
    private val http by lazy { Api.http.newBuilder().readTimeout(60, TimeUnit.SECONDS).build() }

    private val wanted: Boolean get() {
        val me = Api.me ?: return false
        return front && Api.server.isNotEmpty() && Api.problem == null && !Api.onCopy && !Lock.shut && me.optBoolean("signedIn") && !me.optBoolean("locked")
    }

    /** Opens the line or closes it, after anything that decides which: the app came on screen or left it, someone signed in or out, the lock shut. */
    fun sync() {
        if (wanted) {
            if (line?.isActive != true) line = Api.scope.launch { try { run() } finally { listening = false } }
        } else {
            line?.cancel(); line = null; listening = false
            drawing?.cancel(); drawing = null
            marking?.cancel(); marking = null
            // What was missed while away is asked for when the line opens again.
        }
    }

    private suspend fun run() {
        var failures = 0
        while (wanted) {
            val ok = once()
            listening = false
            if (!wanted) return
            failures = if (ok) 1 else failures + 1
            delay(liveWait(failures))
        }
    }

    /** Listens until the line ends. True when it had opened. */
    private suspend fun once(): Boolean {
        val req = runCatching { Request.Builder().url(Api.url("/api/events")).header("Accept", "text/event-stream").build() }.getOrNull() ?: return false
        val call: Call = http.newCall(req)
        val job = kotlin.coroutines.coroutineContext[Job]
        val stop = job?.invokeOnCompletion { call.cancel() } // leaving the screen ends the reading at once
        var opened = false; var signedOut = false
        try {
            withContext(Dispatchers.IO) {
                runCatching {
                    call.execute().use { r ->
                        if (r.code == 401) signedOut = true
                        val src = r.body?.source()
                        if (r.code != 200 || src == null) return@use
                        opened = true
                        withContext(Dispatchers.Main) { listening = true }
                        while (isActive) {
                            val n = liveNotice(src.readUtf8Line() ?: break) ?: continue
                            withContext(Dispatchers.Main) { heard(n) }
                        }
                    }
                }
            }
        } finally { stop?.dispose() }
        if (signedOut && wanted) reload() // signed out elsewhere: the app says so
        return opened
    }

    /**
     * The app is at the front again after being away, however briefly: whatever is shown is asked for again,
     * line or no line, and the way in is looked at now instead of at the next half minute.
     */
    private fun cameBack() {
        greeted = false // the line's hello that follows says nothing this doesn't
        Way.sooner(0)
        due.everything = true
        soon()
    }

    /** The timer behind the line: started once, it only acts while the app is at the front and someone is in. */
    fun watch() {
        if (ticking) return
        ticking = true
        Api.scope.launch { while (true) { delay(5000); if (wanted && !playing && System.currentTimeMillis() - lastAll >= liveEvery(listening)) { due.everything = true; soon() } } }
    }

    private fun heard(n: LiveNotice) {
        if (n.what == "prefs") { Api.refreshSettings(); return } // a setting changed in another of this person's apps: the menu's folds, say
        due.add(n, first = n.what == "hello" && !greeted)
        if (n.what == "hello") greeted = true
        soon()
    }

    private fun soon() {
        if (due.isEmpty || drawing?.isActive == true) return
        // Several notices come together (an episode, its season, its show): one asking for all of them,
        // and not over and over while something plays elsewhere.
        drawing = Api.scope.launch {
            delay(maxOf(1000L, 4000L - (System.currentTimeMillis() - lastDraw)))
            draw()
        }
    }

    private fun draw() {
        val d = due
        due = LiveDue()
        if (!wanted || d.isEmpty) return
        Kept.later() // the phone's own copy takes in what changed
        lastDraw = System.currentTimeMillis()
        Api.quietUntil = lastDraw + 3000 // the app asking by itself isn't someone being here
        if (titles.size + libraries.size > 400) { titles.clear(); libraries.clear() }
        if (d.everything) { greeted = true; lastAll = lastDraw; lastMarks = lastDraw; home++; everyTitle++; everyLibrary++; all++; return }
        if (d.lists && marking?.isActive != true) marking = Api.scope.launch { delay(liveListsWait(System.currentTimeMillis(), lastMarks)); lastMarks = System.currentTimeMillis(); if (wanted) marks++ }
        if (d.home) home++
        if (d.everyTitle) everyTitle++
        for (k in d.titles) titles[k] = (titles[k] ?: 0) + 1
        for (s in d.libraries) libraries[s] = (libraries[s] ?: 0) + 1
    }
}
