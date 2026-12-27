package com.drseussfreak.frontarr

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date
import java.util.concurrent.ConcurrentHashMap

// Audiobookshelf's books and podcasts, through BackTrackarr: its libraries in
// the menu, series, a book's chapters and bookmarks, a podcast's episodes.
// They play in the music player; the place goes back to Audiobookshelf (the
// owner's) or is kept in Frontarr (everyone else's). The same book in Plex is
// shown once, and its page lets you choose which one plays.

/** One file of a book, or an episode, as the player's queue holds it. Times are in milliseconds. */
class ShelfPart(val item: String, val episode: String, val ino: String, val start: Long, val total: Long, val bed: JSONObject?)

object Shelf {
    var libraries by mutableStateOf(listOf<JSONObject>())
    val parts = ConcurrentHashMap<String, ShelfPart>()
    fun refresh() = Api.scope.launch { libraries = runCatching { Api.get("abs").list("libraries") }.getOrDefault(libraries) }
    fun same(a: String, b: String?): Boolean { val x = parts[a] ?: return false; val y = parts[b ?: return false] ?: return false; return x.item == y.item && x.episode == y.episode }

    private class Told(val part: ShelfPart, val state: String, val at: Long, val heard: Long, val new: Boolean)
    private var open = ""; private var last = 0L; private var playing = false; private var session = ""
    // One at a time, in order, so Audiobookshelf's session is opened once.
    private val line = Channel<Told>(Channel.UNLIMITED)
    init {
        Api.scope.launch {
            for (t in line) {
                if (t.new) session = ""
                runCatching { Api.post("abs/place", "item" to t.part.item, "episode" to t.part.episode, "session" to session, "state" to t.state, "time" to t.at / 1000.0, "duration" to t.part.total / 1000.0, "listened" to t.heard / 1000.0, "device" to android.os.Build.MODEL) }.onSuccess { session = it.s("session") }
            }
        }
    }
    @Synchronized fun tell(p: ShelfPart, state: String, at: Long) {
        val key = p.item + "/" + p.episode
        val heard = if (playing && open == key && at > last && at - last < 60000) at - last else 0
        line.trySend(Told(p, state, at, heard, open != key)); open = key; last = at; playing = state == "playing"
    }

    fun play(d: JSONObject, ep: JSONObject?, at: Long) {
        fun ms(o: JSONObject, k: String) = (o.optDouble(k, 0.0) * 1000).toLong()
        val files = if (ep != null) listOf(ep) else d.list("tracks")
        val total = if (ep != null) ms(ep, "duration") else maxOf(ms(d, "duration"), files.lastOrNull()?.let { ms(it, "start") + ms(it, "duration") } ?: 0)
        if (files.isEmpty()) return
        val cards = files.mapIndexed { i, f ->
            val key = listOf("abs", d.s("id"), ep?.s("id") ?: "", i).joinToString("_")
            parts[key] = ShelfPart(d.s("id"), ep?.s("id") ?: "", f.s("ino"), if (ep != null) 0 else ms(f, "start"), total, if (d.has("bedtimeIn")) obj("bedtimeIn" to d.optLong("bedtimeIn")) else null)
            Card(key, "track", ep?.s("title") ?: if (files.size > 1) "${d.s("title")}, part ${i + 1} of ${files.size}" else d.s("title"), thumb = "abs:" + d.s("id"), show = if (ep != null) d.s("title") else d.s("author"))
        }
        val i = if (ep != null) 0 else maxOf(0, files.indexOfLast { at >= ms(it, "start") })
        Sound.shelf(cards, i, at - if (ep != null) 0 else ms(files[i], "start"))
    }
}

private fun JSONObject.at() = (optDouble("at", 0.0) * 1000).toLong()
private fun JSONObject.started() = at() > 30000 && !optBoolean("done")
private fun JSONObject.long() = (optDouble("duration", 0.0) * 1000).toLong()

@Composable
private fun BookPoster(b: JSONObject, under: String? = null) {
    val nav = LocalNav.current
    Column(Modifier.focusRing().clickable { nav.open(Book(b.s("id"), b.s("title"))) }.padding(4.dp)) {
        Picture("abs:" + b.s("id"), name = b.s("title"), ratio = 1f)
        val p = b.optDouble("progress", 0.0)
        if (p > 0 && !b.optBoolean("done")) LinearProgressIndicator({ p.toFloat().coerceAtMost(1f) }, Modifier.fillMaxWidth().padding(top = 4.dp))
        Text((if (b.optBoolean("done")) "✓ " else "") + b.s("title"), maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = FontWeight.Medium, style = MaterialTheme.typography.bodyMedium)
        Dim(under ?: b.s("episodeTitle").ifEmpty { if (b.s("kind") == "podcast") count(b.optInt("episodes"), "episode") else b.s("author") }, lines = 1)
    }
}

@Composable
private fun SeriesPoster(library: String, s: JSONObject) {
    val nav = LocalNav.current
    Column(Modifier.focusRing().clickable { nav.open(BookSeries(library, s.s("id"), s.s("name"))) }.padding(4.dp)) {
        Picture(if (s.s("cover").isEmpty()) "" else "abs:" + s.s("cover"), name = s.s("name"), ratio = 1f)
        Text(s.s("name"), maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = FontWeight.Medium, style = MaterialTheme.typography.bodyMedium); Dim(count(s.optInt("count"), "book"), lines = 1)
    }
}

@Composable
fun ShelfPage(library: String) {
    val books = Shelf.libraries.firstOrNull { it.s("id") == library }?.s("kind") != "podcast"
    var tab by rememberSaveable { mutableStateOf("books") }; var sort by rememberSaveable { mutableStateOf("title") }; var show by rememberSaveable { mutableStateOf("") }
    var text by rememberSaveable { mutableStateOf("") }; var q by rememberSaveable { mutableStateOf("") }
    LaunchedEffect(text) { delay(350); if (q != text.trim()) { q = text.trim() } }
    Column {
        Row(Modifier.padding(horizontal = 12.dp), Arrangement.spacedBy(6.dp), Alignment.CenterVertically) {
            OutlinedTextField(text, { text = it }, Modifier.weight(1f), label = { Text("Search") }, singleLine = true)
            if (books) TextButton({ tab = if (tab == "books") "series" else "books" }, Modifier.focusRing()) { Text(if (tab == "books") "Series" else "Books") }
        }
        if (tab == "books" && q.isEmpty()) Row(Modifier.padding(horizontal = 12.dp), Arrangement.spacedBy(8.dp)) {
            Choice("", listOf("title" to "By title", "author" to "By author", "added" to "Newest first", "year" to "By year", "length" to "Longest first"), sort, show = true) { sort = it }
            Choice("", listOf("" to "Everything", "started" to "Started", "new" to "Not started", "finished" to "Finished"), show, show = true) { show = it }
        }
        // Audiobookshelf's own pages, of 60. Series and books are one grid; what only Plex has comes after them.
        val whole = remember { Whole.of<JSONObject>("abs|$library", 60) }; var plex by remember { mutableStateOf(listOf<Card>()) }; val state = rememberLazyGridState(); val asked = listOf(library, tab, sort, show, q)
        var was by rememberSaveable { mutableStateOf("$asked") }
        LaunchedEffect(asked, Api.changes) {
            val path = "abs/library/$library"
            suspend fun part(p: Int, list: String) = Api.part(if (list == "series") "$path/series" else path, if (list == "series") mapOf("page" to "$p") else mapOf("page" to "$p", "sort" to sort, "show" to show))
            var last = 0
            whole.start = {
                if (q.isNotEmpty()) { val d = Api.get(path, "q" to q); val l = d.list("series").map { it.put("aSeries", true) } + d.list("items"); Whole.Start(l.size, l, more = null) }
                else {
                    val list = if (tab == "series") "series" else "items"; val d = part(0, list); last = maxOf(0, d.optInt("pages") - 1)
                    fun read(x: JSONObject) = x.list(list).onEach { if (list == "series") it.put("aSeries", true) }
                    Whole.Start(d.optInt("total"), read(d)) { at -> val x = part(at / 60, list); Whole.Part(x.optInt("total"), read(x)) }
                }
            }
            whole.keepLoading()
            if (was != "$asked") { was = "$asked"; state.scrollToItem(0) }
            plex = if (q.isEmpty() && tab == "books" && books && show.isEmpty()) runCatching { Api.get(path, "page" to "$last", "sort" to sort, "plex" to "1").cards("plexOnly") }.getOrDefault(listOf()) else listOf()
        }
        whole.Follow(state, 0)
        if (whole.problem.isNotEmpty()) Dim(whole.problem, Modifier.padding(12.dp))
        if (whole.total < 0) { if (whole.problem.isEmpty()) Waiting(); return@Column }
        if (whole.total == 0 && plex.isEmpty()) return@Column Empty(if (q.isEmpty()) "Nothing here yet." else "Nothing found.")
        LazyVerticalGrid(PosterCells(posterSize()), Modifier.fillMaxSize(), state, contentPadding = PaddingValues(12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            items(whole.count) { i -> val x = whole[i]; if (x == null) Waiting(1f) else key(x.s("id")) { if (x.optBoolean("aSeries")) SeriesPoster(library, x) else BookPoster(x) } }
            if (plex.isNotEmpty()) { item(span = { GridItemSpan(maxLineSpan) }) { Head("Only in Plex", Modifier.padding(top = 12.dp)) }; items(plex) { Poster(it) } }
        }
    }
}

@Composable
fun BookSeriesPage(library: String, id: String) = Loading(id, { Api.get("abs/series/$library/$id") }) { d ->
    LazyVerticalGrid(PosterCells(posterSize()), Modifier.fillMaxSize(), contentPadding = PaddingValues(12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) { items(d.list("items")) { BookPoster(it, it.s("series").ifEmpty { null }) } }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun BookPage(id: String) = Loading(id, { Api.get("abs/item/$id") }) { d ->
    val nav = LocalNav.current; val pod = d.s("kind") == "podcast"; val on = d.started(); val done = d.optBoolean("done")
    fun mark(finished: Boolean, episode: String = "") { Api.run({ Api.changes++ }) { Api.post("abs/place", "item" to id, "episode" to episode, "state" to if (finished) "finished" else "unfinished") } }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Picture("abs:$id", name = d.s("title"), ratio = 1f, modifier = Modifier.widthIn(max = 220.dp))
                Text(d.s("title"), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
                if (d.s("subtitle").isNotEmpty()) Dim(d.s("subtitle"))
                Text(listOf(d.s("author").let { if (it.isEmpty()) "" else "By $it" }, d.s("narrator").let { if (it.isEmpty()) "" else "Read by $it" }).filter { it.isNotEmpty() }.joinToString(" · "))
                d.list("inSeries").forEach { s -> TextButton({ nav.open(BookSeries(d.s("library"), s.s("id"), s.s("name"))) }, Modifier.focusRing(), contentPadding = PaddingValues(0.dp)) { Text(s.s("name") + s.s("sequence").let { if (it.isEmpty()) "" else ", book $it" }) } }
                Dim(listOf(d.s("year"), length(d.long()), if (done) "Finished" else if (on) "${(d.optDouble("progress", 0.0) * 100).toInt()}% heard" else "").filter { it.isNotEmpty() }.joinToString(" · "))
                if (!pod) FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (d.list("tracks").isNotEmpty()) Button({ Shelf.play(d, null, if (on) d.at() else 0) }, Modifier.focusRing()) { Text(if (on) "Carry on at " + clock(d.at()) else if (done) "Listen again" else "Play") }
                    if (on) OutlinedButton({ Shelf.play(d, null, 0) }, Modifier.focusRing()) { Text("Start over") }
                    if (d.s("plex").isNotEmpty()) OutlinedButton({ Api.run { val t = Api.get("title/" + d.s("plex")); val l = t.cards("tracks"); if (l.isEmpty()) Api.notice = "Plex has no files for this one." else Sound.play(l, maxOf(0, l.indexOfFirst { it.key == t.s("resume") })) } }, Modifier.focusRing()) { Text("Play the Plex copy") }
                    OutlinedButton({ mark(!done) }, Modifier.focusRing()) { Text(if (done) "Mark not finished" else "Mark finished") }
                }
                if (d.s("plex").isNotEmpty()) TextButton({ nav.open(Title(d.s("plex"), d.s("title"))) }, Modifier.focusRing(), contentPadding = PaddingValues(0.dp)) { Text("This book is in Plex too. Each copy keeps its own place.") }
                Dim(if (d.optBoolean("savesPlace")) "Your place is kept in Audiobookshelf, so its own apps carry on where you stop here." else "Your place is kept in Frontarr. Audiobookshelf itself only knows the owner’s.")
                if (d.s("description").isNotEmpty()) Text(d.s("description"))
            }
        }
        val marks = d.list("bookmarks"); val chapters = d.list("chapters")
        if (marks.isNotEmpty()) { item { Head("Bookmarks", Modifier.padding(top = 14.dp)) }; items(marks) { b -> val t = (b.optDouble("time") * 1000).toLong(); Line(b.s("title").ifEmpty { "Bookmark" }, clock(t)) { Shelf.play(d, null, t) } } }
        if (chapters.isNotEmpty()) { item { Head("Chapters", Modifier.padding(top = 14.dp)) }; itemsIndexed(chapters) { i, c ->
            val from = (c.optDouble("start") * 1000).toLong(); val to = (c.optDouble("end") * 1000).toLong(); val here = on && d.at() in from until to
            Line((if (here) "▶ " else "") + c.s("title").ifEmpty { "Chapter ${i + 1}" }, clock(to - from)) { Shelf.play(d, null, if (here) d.at() else from) }
        } }
        if (pod) { item { Head("Episodes", Modifier.padding(top = 14.dp)) }; items(d.list("parts")) { e ->
            Column(Modifier.fillMaxWidth().padding(vertical = 8.dp)) {
                Text(e.s("title"), fontWeight = FontWeight.Medium)
                Dim(listOf(if (e.optLong("published") > 0) DateFormat.getDateInstance(DateFormat.MEDIUM).format(Date(e.optLong("published") * 1000)) else "", e.s("number"), length(e.long()), if (e.optBoolean("done")) "Finished" else if (e.started()) clock(e.long() - e.at()) + " left" else "").filter { it.isNotEmpty() }.joinToString(" · "))
                if (e.s("description").isNotEmpty()) Dim(e.s("description"), lines = 3)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Button({ Shelf.play(d, e, if (e.started()) e.at() else 0) }, Modifier.focusRing()) { Text(if (e.started()) "Carry on" else "Play") }; TextButton({ mark(!e.optBoolean("done"), e.s("id")) }, Modifier.focusRing()) { Text(if (e.optBoolean("done")) "Mark not finished" else "Mark finished") } }
            }
        } }
    }
}

@Composable
private fun Line(text: String, time: String, act: () -> Unit) = Row(Modifier.fillMaxWidth().focusRing().clickable(onClick = act).padding(8.dp, 13.dp), Arrangement.spacedBy(12.dp)) { Text(text, Modifier.weight(1f)); Dim(time) }
