package com.drseussfreak.frontarr

import android.app.SearchManager
import android.content.Intent
import android.os.SystemClock
import android.provider.MediaStore
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import org.json.JSONObject

/** What was asked for from outside: Google Assistant, a shortcut on the home
 *  screen, or another app. It waits here until Frontarr is signed in, unlocked
 *  and someone has said who is watching, and is dropped after two minutes, so
 *  nothing starts as a surprise. */
object Door {
    data class Wish(val what: String, val words: String = "", val kind: String = "")
    var wish by mutableStateOf<Wish?>(null)
        private set
    private var at = 0L
    /** Words for the search page, taken by it once. */
    var words by mutableStateOf("")

    fun from(i: Intent?) {
        val w = read(i ?: return) ?: return
        wish = w; at = SystemClock.elapsedRealtime()
        // Turning the phone, or opening it from the list of recent apps, doesn't ask again.
        i.action = Intent.ACTION_MAIN; i.data = null
    }
    /** "Play … on Frontarr", "search for … on Frontarr", and frontarr://open?page=live, search?q=…, play?q=…, continue. */
    private fun read(i: Intent): Wish? {
        if (i.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0) return null
        val q = i.getStringExtra(SearchManager.QUERY)?.trim()?.take(200) ?: ""
        return when (i.action) {
            MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH -> if (q.isEmpty()) Wish("continue") else Wish("play", q, when (i.getStringExtra(MediaStore.EXTRA_MEDIA_FOCUS)) { MediaStore.Audio.Artists.ENTRY_CONTENT_TYPE -> "artist"; MediaStore.Audio.Albums.ENTRY_CONTENT_TYPE -> "album"; "vnd.android.cursor.item/audio" -> "track"; else -> "" })
            Intent.ACTION_SEARCH, "com.google.android.gms.actions.SEARCH_ACTION" -> Wish("search", q)
            Intent.ACTION_VIEW -> i.data?.takeIf { it.scheme == "frontarr" && it.isHierarchical }?.let { u ->
                val words = u.getQueryParameter("q")?.trim()?.take(200) ?: ""
                when (u.host) {
                    "open" -> Wish("open", (u.getQueryParameter("page") ?: "").trim().take(60))
                    "search" -> Wish("search", words)
                    "play" -> if (words.isEmpty()) Wish("continue") else Wish("play", words)
                    "continue" -> Wish("continue")
                    else -> null
                }
            }
            else -> null
        }
    }
    suspend fun answer(nav: Nav) {
        val w = wish ?: return
        wish = null
        if (SystemClock.elapsedRealtime() - at > 120_000) return
        Api.attempt { when (w.what) {
            "search" -> { nav.play = null; words = w.words; nav.top("search") }
            "open" -> { val p = page(w.words); if (p != null) { nav.play = null; nav.top(p) } else { words = w.words; nav.top("search") } }
            "continue" -> {
                val c = Api.get("home").list("rows").firstOrNull { it.s("title") == "Continue watching" }?.cards("cards")?.firstOrNull() ?: throw Failure("There’s nothing to carry on with.")
                play(nav, c)
            }
            "play" -> {
                val c = best(Api.get("search", "q" to w.words).cards("cards"), w.words, w.kind)
                if (c != null) play(nav, c) else { words = w.words; nav.top("search") }
            }
        } }
    }
    /** A page by its id, its name, or its name in the language in use. */
    fun page(said: String): String? = places().filter { it.kind.isEmpty() }.let { l ->
        l.firstOrNull { it.id == said } ?: l.firstOrNull { it.title.equals(said, true) || Tr.of(it.title).equals(said, true) } ?: l.firstOrNull { said.length > 3 && it.title.contains(said, true) }
    }?.id
    /** The title with that very name, else the first one that can be played. */
    fun best(l: List<Card>, said: String, kind: String = ""): Card? {
        fun plain(s: String) = s.lowercase().filter { it.isLetterOrDigit() }
        val can = l.filter { it.type in listOf("movie", "show", "episode", "artist", "album", "track") }
        val of = can.filter { it.type == kind }.ifEmpty { can }
        return of.firstOrNull { plain(it.title) == plain(said) } ?: of.firstOrNull()
    }
    private suspend fun play(nav: Nav, c: Card) {
        if (c.type == "movie" || c.type == "episode") return nav.play(c)
        val d = Api.get("title/${c.key}")
        if (c.isSound) {
            // Just opened, the player may take a moment to be there.
            for (n in 1..50) { if (Sound.controller != null) break; delay(100) }
            val t = if (c.type == "track") listOf(c) else d.cards("tracks")
            return if (t.isEmpty()) nav.open(Title(c.key, c.title)) else { nav.play = null; Sound.play(t) }
        }
        val eps = d.cards("episodes")
        val n = d.optJSONObject("next")?.card() ?: eps.firstOrNull { !it.watched && it.season > 0 } ?: eps.firstOrNull()
        if (n != null) nav.play(n) else nav.open(Title(c.key, c.title))
    }
}

/** Plain words: "unwatched horror films after 2015". The server reads them
 *  with no AI. "Have AI read it" asks Gemini, then OpenAI; Claude only after a
 *  yes from the owner, for that one question. */
@Composable
fun PlainWords(q: String, whole: Whole<Card>) {
    var d by remember(q) { mutableStateOf<JSONObject?>(null) }; var busy by remember(q) { mutableStateOf("") }
    suspend fun ask(vararg more: Pair<String, String>) {
        suspend fun get(m: Map<String, String>) = Api.any("ask", mapOf("q" to q, "whole" to "1") + m).also { if (!it.has("cards")) it.put("cards", it.optJSONArray("results") ?: org.json.JSONArray()) }
        val a = get(more.toMap())
        fun begin(x: JSONObject) = Whole.begin(x, whole.size, JSONObject::card, "ask", mapOf("q" to q))
        // If the server forgets the list, the words are read again; what an AI read isn't asked for a second time.
        whole.start = if (more.isEmpty()) ({ begin(get(mapOf())) }) else null
        whole.take { begin(a) }; d = a
    }
    fun ai(claude: Boolean) { busy = if (claude) "Asking Claude…" else "Asking AI…"; Api.run { try { if (claude) ask("ai" to "1", "claude" to "1") else ask("ai" to "1") } finally { busy = "" } } }
    LaunchedEffect(q) { whole.start = null; whole.set(listOf()); Api.attempt { ask() } }
    val a = d
    Column(Modifier.widthIn(max = 640.dp), Arrangement.spacedBy(8.dp)) {
        if (busy.isNotEmpty() || a == null) return@Column Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) { CircularProgressIndicator(Modifier.size(20.dp)); Dim(busy.ifEmpty { "Looking…" }) }
        val got = a.strings("understood"); val left = a.strings("unknown")
        Text(if (got.isEmpty()) "Nothing in that was understood." else "Looking for: " + got.joinToString { Tr.of(it) } + ".")
        if (left.isNotEmpty()) Dim("Left out: " + left.joinToString() + ".")
        if (a.s("ai").isNotEmpty()) Dim("Read by " + a.s("ai") + ".")
        if (a.s("ai_problem").isNotEmpty()) Text(a.s("ai_problem"), color = MaterialTheme.colorScheme.error)
        if (a.optBoolean("needs_claude")) {
            Text("Gemini and OpenAI couldn’t read this just now. Claude can, and that uses your Claude credit.")
            Button({ ai(true) }, Modifier.focusRing()) { Text("Use Claude this once") }
        } else if (a.optBoolean("can_ai") && a.s("ai").isEmpty()) {
            OutlinedButton({ ai(false) }, Modifier.focusRing()) { Text("Have AI read it") }
            Dim("Gemini first, then OpenAI. Claude only if you say yes.")
        }
        val n = whole.count
        Dim(if (n == 0) "Nothing matches all of that. Try fewer words." else if (n == 1) "1 result" else "%,d results".format(n))
    }
}
