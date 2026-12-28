package com.drseussfreak.frontarr

import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.foundation.text.KeyboardOptions
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import coil.compose.AsyncImage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
fun Picture(path: String, kind: String = "poster", name: String = "", ratio: Float = 2f / 3, modifier: Modifier = Modifier) = Box(modifier.aspectRatio(ratio).clip(MaterialTheme.shapes.medium).background(MaterialTheme.colorScheme.surfaceVariant), Alignment.Center) {
    Text(name, Modifier.padding(6.dp).clearAndSetSemantics { }, style = MaterialTheme.typography.labelSmall, textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant)
    Api.image(path, kind)?.let { Shown(it, null, ContentScale.Crop) }
}

/** A picture that is asked for again, while it is on the page, until it comes. */
@Composable
fun Shown(url: String, name: String?, scale: ContentScale) {
    var tries by remember(url) { mutableIntStateOf(0) }; var failed by remember(url) { mutableStateOf(false) }
    if (failed) LaunchedEffect(url, tries) { delay(listOf(800L, 2500, 6000, 15000, 30000, 60000)[minOf(tries, 5)]); failed = false; tries++ }
    key(url, tries) { AsyncImage(url, name, Modifier.fillMaxSize(), contentScale = scale, onError = { failed = true }) }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Poster(c: Card, modifier: Modifier = Modifier, inContinue: Boolean = false, upNext: Boolean = false) {
    val nav = LocalNav.current
    var menu by remember { mutableStateOf(false) }; var adding by remember { mutableStateOf(false) }
    val spot = LocalSpot.current; val id = LocalRow.current + "|" + c.key
    Box(modifier) {
        Column(Modifier.tvSpot(id).focusRing().onKeyEvent { if (it.key == androidx.compose.ui.input.key.Key.Menu) { if (it.type == androidx.compose.ui.input.key.KeyEventType.KeyUp) menu = true; true } else false }.combinedClickable(onLongClickLabel = "More actions", onLongClick = { menu = true }) { spot.last = id; if (c.type == "track") Sound.play(listOf(c)) else nav.open(Title(c.key, c.title)) }.padding(4.dp).semantics(mergeDescendants = true) { contentDescription = c.spoken }) {
            PosterFace(c)
        }
        DropdownMenu(menu, { menu = false }) {
            fun act(f: () -> Unit): () -> Unit = { menu = false; f() }
            if (c.type == "movie" || c.type == "episode") DropdownMenuItem({ Text("Play") }, act { nav.play(c) })
            if (c.type == "track") { DropdownMenuItem({ Text("Play next") }, act { Sound.add(listOf(c), true) }); DropdownMenuItem({ Text("Add to queue") }, act { Sound.add(listOf(c), false) }) }
            if (!c.isSound) DropdownMenuItem({ Text(if (c.watched) "Mark as unwatched" else "Mark as watched") }, act { Api.mark(c.key, !c.watched) })
            DropdownMenuItem({ Text("Add to a list") }, act { adding = true })
            if (inContinue) DropdownMenuItem({ Text("Remove from Continue") }, act { Api.dropContinue(c) })
            if (upNext) DropdownMenuItem({ Text("Not now") }, act { Api.notNow(c) })
            LocalRowChange.current?.let { change -> DropdownMenuItem({ Text("Change this row") }, act(change)) }
        }
    }
    if (adding) AddToList(c) { adding = false }
}

/** The picture with its marks, and the words under it. [over] is drawn on the picture. */
@Composable
fun PosterFace(c: Card, over: @Composable BoxScope.() -> Unit = {}) {
    Box {
        Picture(c.picture, "poster", c.heading, if (c.isSound) 1f else 2f / 3)
        val b = if (c.left > 0) "${c.left}" else if (c.watched && !c.isSound) "✓" else ""
        if (b.isNotEmpty()) Text(b, Modifier.align(Alignment.TopEnd).padding(6.dp).background(Color(0xcc000000), MaterialTheme.shapes.small).padding(7.dp, 2.dp), Color.White, style = MaterialTheme.typography.labelMedium)
        if (c.offset > 0 && c.duration > 0) LinearProgressIndicator({ minOf(1f, c.offset.toFloat() / c.duration) }, Modifier.align(Alignment.BottomCenter).fillMaxWidth().padding(6.dp))
        over()
    }
    Name(c.heading, Modifier.padding(top = 4.dp).clearAndSetSemantics { }, maxLines = 1, fontWeight = FontWeight.Medium, style = MaterialTheme.typography.bodyMedium)
    if (c.detail.isNotEmpty()) Name(c.detail, Modifier.clearAndSetSemantics { }, MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, style = MaterialTheme.typography.bodyMedium)
}

@Composable
fun posterSize(): Dp { val n = Api.settings.optInt("posters", 150).coerceIn(90, 300); return if (LocalWide.current) n.dp else (minOf(n, 150) * 0.72).dp }

@Composable
fun Shelf(title: String, cards: List<Card>) = CompositionLocalProvider(LocalRow provides title) { Column(Modifier.padding(bottom = 18.dp)) {
    Head(title, Modifier.padding(16.dp, 6.dp))
    LazyRow(contentPadding = PaddingValues(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) { itemsIndexed(cards, key = { i, c -> "$i${c.key}" }) { _, c -> Poster(c, Modifier.width(posterSize()), title == "Continue watching" || title == "Continue listening", title == "Up next") } }
} }

@Composable
fun HomePage() = Loading("home" to Live.home, { Api.get("home") }) { h ->
    val o = Api.settings.optJSONObject("home") ?: JSONObject(); val order = o.strings("order"); val hide = o.strings("hidden")
    val all = h.list("rows"); val by = all.associateBy { it.s("title") }
    homeTitles = all.map { it.s("title") }
    val rows = HomeOrder.shown(homeTitles, order, hide).mapNotNull { by[it] }
    if (rows.isEmpty()) Empty("Nothing here yet. Frontarr is still copying your library from Plex.")
    else LazyColumn(Modifier.fillMaxSize()) { items(rows, key = { it.s("title") }) { HomeShelf(it) } }
}

/** Posters of the chosen size, but never fewer than two in a row, however narrow the space. */
class PosterCells(val size: Dp) : GridCells {
    override fun androidx.compose.ui.unit.Density.calculateCrossAxisCellSizes(availableSize: Int, spacing: Int): List<Int> {
        val n = maxOf(2, (availableSize + spacing) / (size.roundToPx() + spacing)); val room = availableSize - spacing * (n - 1)
        return List(n) { room / n + if (it < room % n) 1 else 0 }
    }
    override fun equals(other: Any?) = other is PosterCells && other.size == size
    override fun hashCode() = size.hashCode()
}

@Composable
fun SearchPage() {
    var text by rememberSaveable { mutableStateOf("") }; val whole = remember { Whole.of<Card>("search") }; val grid = rememberLazyGridState()
    // Read as plain words instead, until the words change.
    var plain by rememberSaveable { mutableStateOf("") }; var looked by rememberSaveable { mutableStateOf("") }
    val pick = remember { Picking() }
    // Other words find other titles: nothing stays ticked out of sight.
    val asked = text.trim() + "\n" + plain; var ticked by remember { mutableStateOf(asked) }
    LaunchedEffect(asked) { if (ticked != asked) { ticked = asked; pick.clear() } }
    LaunchedEffect(Door.words) { if (Door.words.isNotEmpty()) { text = Door.words; plain = ""; Door.words = "" } }
    // Asked again when the words change, and when what is found may have changed (Live.kt): then quietly, the words staying as they are.
    LaunchedEffect(text, plain, Live.lists, Api.changes) {
        if (plain.isNotEmpty()) return@LaunchedEffect
        val q = text.trim(); if (q.isEmpty()) { looked = ""; whole.start = null; whole.set(listOf()); return@LaunchedEffect }
        delay(250); whole.ask("search", mapOf("q" to q), JSONObject::card); whole.keepLoading()
        if (looked != q) { looked = q; grid.scrollToItem(0) }
    }
    WholePosters(whole, grid, pick = pick) {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            OutlinedTextField(text, { text = it; plain = "" }, Modifier.widthIn(max = 560.dp).fillMaxWidth(), label = { Text("Titles, people, music, books") }, singleLine = true)
            if (plain.isNotEmpty()) PlainWords(plain, whole)
            else {
                if (looked.isNotEmpty() && whole.total == 0) Dim("Nothing in your library matches. Try part of the title, or an actor’s name, or read it as plain words, like “90s comedies under 2 hours”.")
                if (text.isNotBlank()) OutlinedButton({ plain = text.trim(); looked = "" }, Modifier.focusRing()) { Text("Read it as plain words") }
                if (looked.isNotEmpty() && whole.total > 0) Dim(count(whole.total, "title"))
            }
            if (whole.count > 0 || pick.on) SelectButton(pick, whole)
        }
    }
}

fun smart(type: String) = obj("type" to type, "match" to "all", "rules" to JSONArray(), "sort" to "title", "desc" to false, "limit" to 0)
fun ready(r: JSONObject): Boolean = if (r.has("rules") && !r.isNull("rules")) r.list("rules").let { it.isNotEmpty() && it.all(::ready) } else r.s("value").isNotBlank()

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LibraryPage(lib: JSONObject) {
    val id = lib.s("id"); val kind = lib.s("kind"); val nav = LocalNav.current; val wide = LocalWide.current
    var s by remember { mutableStateOf(smart(lib.s("type")).apply { Api.settings.optJSONObject("library")?.optJSONObject(id)?.let { o -> o.keys().forEach { k -> if (!o.isNull(k) && o.s(k).isNotEmpty()) put(k, o.get(k)) } } }) }
    val whole = remember { Whole.of<Card>("items|$id") }; var marks by remember { mutableStateOf(listOf<Mark>()) }; var big by remember { mutableStateOf<String?>(null) }; val grid = rememberLazyGridState(); val scope = rememberCoroutineScope()
    var open by remember { mutableStateOf(wide && !Tv.on && Api.settings.optBoolean("filters", true)) }
    var manage by remember { mutableStateOf(false) }
    if (manage) ManageLibrary(id, lib.s("title")) { manage = false }
    val pick = remember { Picking() }
    // Another choice of titles: nothing stays ticked out of sight.
    fun set(n: JSONObject) { pick.clear(); s = n; scope.launch { grid.scrollToItem(0) }; Api.keep("library", (Api.settings.optJSONObject("library") ?: JSONObject()).copy().put(id, n)) }
    fun query(type: String = s.s("type"), sort: String = s.s("sort")): Map<String, String> {
        val r = if (type == s.s("type")) s.list("rules").filter(::ready) else listOf()
        return mapOf("section" to id, "type" to type, "sort" to sort, "desc" to if (s.optBoolean("desc")) "1" else "", "then" to s.s("then"), "thenDesc" to if (s.optBoolean("thenDesc")) "1" else "", "rules" to if (r.isEmpty()) "" else obj("match" to s.s("match"), "rules" to JSONArray(r)).toString())
    }
    LaunchedEffect(s.toString(), Api.changes) {
        delay(200); whole.ask("items", query() + ("marks" to "1"), JSONObject::card) { marks = it.marks() }
        whole.keepLoading()
    }
    // New titles here, its scan ended, something was watched, or it is simply time (Live.kt). A long list isn't pulled
    // from under a reader who is far down it: it is asked for when they are back near the top.
    val news = Live.library(id); var heard by remember { mutableIntStateOf(news) }
    val nearTop by remember { derivedStateOf { grid.firstVisibleItemIndex < 24 } }
    LaunchedEffect(news, nearTop) { if (news != heard && nearTop) { heard = news; try { whole.load() } catch (e: java.io.IOException) { } } }
    val on = s.list("rules").count(::ready)
    Row(Modifier.fillMaxSize()) {
        Box(Modifier.weight(1f)) {
            WholePosters(whole, grid, s.s("type") in listOf("artist", "album", "track"), pick) {
                Column {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), itemVerticalAlignment = Alignment.CenterVertically) {
                        val kinds = when (kind) { "artist" -> listOf("artist" to "Artists", "album" to "Albums", "track" to "Tracks"); "audiobook" -> listOf("artist" to "Authors", "album" to "Books", "track" to "Parts"); "show" -> listOf("show" to "Shows", "episode" to "Episodes"); else -> listOf("movie" to "Movies") } + ("folders" to "Folders")
                        Choice("Show", kinds, s.s("type"), show = true) { if (it == "folders") nav.open(FolderPage(id, "", lib.s("title"))) else set(s.copy().put("type", it)) }
                        OutlinedButton({ open = !open; if (wide && !Tv.on) Api.keep("filters", open) }, Modifier.focusRing()) { Text((if (open) "Hide filters" else "Filters") + if (on > 0) " ($on on)" else "") }
                        var second by remember { mutableStateOf(false) }
                        SortChoices(s, second, ::set)
                        if (kind != "audiobook") OutlinedButton({ Api.run { nav.all(Api.get("items", *query(when (kind) { "show" -> "episode"; "artist" -> "track"; else -> s.s("type") }, "random").toList().toTypedArray()).cards("cards")) } }, Modifier.focusRing()) { Text("Shuffle") }
                        SelectButton(pick, whole)
                        // The rest is under More: a second sort, and managing the library (owner).
                        val owns = Api.me?.optBoolean("owner") == true && id.all(Char::isDigit)
                        if (owns || (!second && s.s("then").isEmpty())) Choice("More", buildList { if (!second && s.s("then").isEmpty()) add("then" to "Then sort by…"); if (owns) add("manage" to "Manage library") }, "") { if (it == "then") second = true else manage = true }
                    }
                    if (open && !wide) FilterPanel(s, lib, ::set)
                    if (whole.total >= 0) Dim(count(whole.total, "title"), Modifier.padding(6.dp))
                }
            }
            BigMark(big)
        }
        // The strip follows the last title of the first line, so a letter jumped to is the one that stands out.
        val seen by remember { derivedStateOf { val l = grid.layoutInfo.visibleItemsInfo.filter { it.index > 0 }; val y = l.firstOrNull { it.offset.y + it.size.height / 2 >= 0 }?.offset?.y; maxOf(0, (l.lastOrNull { it.offset.y == y }?.index ?: 1) - 1) } }
        if (marks.size > 1) MarkStrip(marks, seen, { big = it }) { m -> scope.launch { grid.scrollToItem(if (m.at == 0) 0 else m.at + 1) } }
        if (open && wide) { VerticalDivider(); Box(Modifier.width(280.dp).fillMaxHeight().verticalScroll(rememberScrollState()).padding(14.dp)) { FilterPanel(s, lib, ::set) } }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun DetailPage(key: String) = Loading(key to Live.title(key), { Api.get("title/$key") }) { d ->
    val c = d.optJSONObject("card")!!.card(); val nav = LocalNav.current; val wide = LocalWide.current; val context = LocalContext.current
    val eps = d.cards("episodes"); val tracks = d.cards("tracks")
    val next = if (c.type == "show") d.optJSONObject("next")?.card() ?: eps.firstOrNull { it.offset > 0 } ?: eps.firstOrNull { !it.watched && it.season > 0 } ?: eps.firstOrNull() else if (c.type == "movie" || c.type == "episode") c else null
    var season by rememberSaveable { mutableIntStateOf(-1) }; val seasons = eps.map { it.season }.distinct(); val at = if (season in seasons) season else next?.season ?: 1
    var more by remember { mutableStateOf(JSONObject()) }; var adding by remember { mutableStateOf(false) }; var files by remember { mutableStateOf(false) }; var asking by remember { mutableStateOf(false) }; var editing by remember { mutableStateOf(false) }
    LaunchedEffect(key) { if (!c.isSound) runCatching { more = Api.get("more/$key") } }
    LaunchedEffect(d) { (eps + c).forEach { Downloads.heard(it) } }
    val about: @Composable () -> Unit = {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            if (c.showKey.isNotEmpty() && c.show.isNotEmpty()) TextButton({ nav.open(Title(c.showKey, c.show)) }, Modifier.focusRing(), contentPadding = PaddingValues(2.dp)) { Text(if (c.type == "episode") "${c.show} · ${c.number}" else c.show) }
            Name(c.title, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
            Dim(listOf(if (c.year > 0) "${c.year}" else "", d.s("contentRating"), length(c.duration), d.s("studio")).filter { it.isNotEmpty() }.joinToString("  ·  "))
            val facts = d.strings("badges") + d.strings("scores"); if (facts.isNotEmpty()) Text(facts.joinToString("  ·  "), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (next != null) {
                    Button({ nav.play(next) }, Modifier.tvSpot("play", first = true).focusRing()) { Text((if (next.offset > 0) "Resume" else "Play") + if (c.type == "show") " " + next.number else if (next.offset > 0) " from " + clock(next.offset) else "") }
                }
                if (tracks.isNotEmpty()) {
                    val r = tracks.indexOfFirst { it.key == d.s("resume") }
                    Button({ Sound.play(tracks, maxOf(0, r)) }, Modifier.focusRing()) { Text(if (r < 0) "Play" else "Carry on") }
                    OutlinedButton({ Sound.play(tracks.shuffled()) }, Modifier.focusRing()) { Text("Shuffle") }
                    if (d.s("resume").isEmpty()) OutlinedButton({ instantMix(c.key) }, Modifier.focusRing()) { Text("Instant mix") }
                }
                if (c.type == "movie" || c.type == "episode") DownloadButton(c, d.list("files").firstOrNull()?.optLong("size") ?: 0, d.s("summary"))
                if (!c.isSound) OutlinedButton({ Api.mark(c.key, !c.watched) }, Modifier.focusRing()) { Text(if (c.watched) "Mark as unwatched" else "Mark as watched") }
                OutlinedButton({ adding = true }, Modifier.focusRing()) { Text("Add to a list") }
                // One main action and a few beside it; the rest is under More, in the same order as the web and the Mac.
                var shareAsk by remember { mutableStateOf("") }
                ShareButtons(c.key, next, menu = true, ask = shareAsk) { shareAsk = "" }
                val mine = Math.round(d.optDouble("myRating", 0.0)).toInt()
                Choice("My rating", listOf("-1" to "Not rated") + (10 downTo 1).map { "$it" to "$it of 10" }, if (mine > 0) "$mine" else "-1", show = true) { Api.run({ Api.changes++ }) { Api.post("rate/$key", "rating" to it.toInt()) } }
                val links = d.optJSONObject("links") ?: JSONObject()
                val again = (next != null && next.offset > 0) || (tracks.isNotEmpty() && d.s("resume").isNotEmpty())
                Choice("More", buildList { if (again) add("start" to "Start over"); if (eps.size > 1) add("shuffle" to "Shuffle episodes"); if (d.optBoolean("inContinue")) add("continue" to "Remove from Continue")
                    add("share" to "Share"); if (next != null) add("elsewhere" to "Play on another device"); if (Center.requests && (c.type == "movie" || c.type == "show")) add("ask" to "Ask for this")
                    if (tracks.isNotEmpty()) { add("next" to "Play next"); add("queue" to "Add to queue") }; if (d.list("files").isNotEmpty()) add("files" to "File details")
                    if (Api.me?.optBoolean("owner") == true && c.key.all(Char::isDigit) && c.type in listOf("movie", "show", "season", "episode", "artist", "album", "track")) add("edit" to "Edit…"); links.keys().forEach { add(links.s(it) to "$it page") } }, "", show = false) {
                    when (it) { "start" -> if (next != null && next.offset > 0) nav.play(next, true) else Sound.play(tracks, 0, true); "continue" -> Api.dropContinue(c); "share", "elsewhere" -> shareAsk = it; "ask" -> asking = true
                        "shuffle" -> nav.all(eps.filter { e -> e.season > 0 }.shuffled()); "next" -> Sound.add(tracks, true); "queue" -> Sound.add(tracks, false); "files" -> files = true; "edit" -> editing = true; else -> if (it.startsWith("https://")) runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(it))) } }
                }
            }
            if (d.s("tagline").isNotEmpty()) Text(d.s("tagline"), fontStyle = FontStyle.Italic)
            if (d.s("summary").isNotEmpty()) Text(d.s("summary"), Modifier.widthIn(max = 720.dp))
            if (d.strings("genres").isNotEmpty()) Dim(d.strings("genres").joinToString())
            if (d.strings("directors").isNotEmpty()) Dim("Directed by " + d.strings("directors").joinToString())
            if (d.list("cast").isNotEmpty()) Dim("With " + d.list("cast").take(10).joinToString { it.s("tag") })
        }
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
        item { val pic: @Composable (Dp) -> Unit = { w -> Picture(c.picture, "poster", c.title, if (c.isSound) 1f else 2f / 3, Modifier.width(w)) }
            if (wide) Row(Modifier.padding(16.dp), Arrangement.spacedBy(24.dp)) { pic(210.dp); about() } else Column(Modifier.padding(16.dp), Arrangement.spacedBy(14.dp)) { pic(140.dp); about() } }
        if (d.list("albums").isNotEmpty()) item { Shelf("Albums", d.cards("albums")) }
        itemsIndexed(tracks) { i, t -> Row(Modifier.fillMaxWidth().padding(horizontal = 12.dp).focusRing().clickable { Sound.play(tracks, i) }.padding(8.dp, 13.dp), Arrangement.spacedBy(12.dp)) { Dim("${if (t.episode > 0) t.episode else i + 1}", Modifier.width(30.dp)); Text(t.title, Modifier.weight(1f)); Dim(clock(t.duration)) } }
        if (eps.isNotEmpty()) {
            item { Row(Modifier.padding(16.dp, 8.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { Head("Episodes"); if (seasons.size > 1) Choice("", seasons.map { "$it" to if (it == 0) "Specials" else "Season $it" }, "$at", show = true) { season = it.toInt() }
                val left = eps.filter { it.season == at && !Downloads.has(it.key) }; if (left.isNotEmpty()) OutlinedButton({ askToNotify(context); Downloads.get(left) }, Modifier.focusRing()) { Text(if (at == 0) "Download specials" else "Download season $at") } } }
            items(eps.filter { it.season == at }, key = { it.key }) { e ->
                Row(Modifier.fillMaxWidth().padding(12.dp, 4.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                    Row(Modifier.weight(1f).focusRing().clickable { nav.open(Title(e.key, e.title)) }.padding(6.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                        Box(Modifier.width(120.dp)) { Picture(e.thumb, "still", e.number, 16f / 9); if (e.offset > 0 && e.duration > 0) LinearProgressIndicator({ minOf(1f, e.offset.toFloat() / e.duration) }, Modifier.align(Alignment.BottomCenter).padding(5.dp)) }
                        Column { Text("${e.episode}. ${e.title}", maxLines = 2, overflow = TextOverflow.Ellipsis); Dim(listOf(if (e.watched) "Watched" else "", length(e.duration), Downloads.items[e.key]?.let { k -> if (k.optBoolean("done")) "Downloaded" else if (k.optBoolean("failed")) "Download failed" else "Downloading…" } ?: "").filter { it.isNotEmpty() }.joinToString(" · ")) }
                    }
                    OutlinedButton({ nav.play(e) }, Modifier.focusRing().semantics { contentDescription = "Play ${e.title}" }) { Text("Play") }
                }
            }
        }
        val x = more.list("extras")
        if (x.isNotEmpty()) item { Head("Trailers and extras", Modifier.padding(16.dp, 10.dp)); LazyRow(contentPadding = PaddingValues(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) { items(x) { e -> Column(Modifier.width(220.dp).focusRing().clickable { nav.start(Play(e.s("key"))) }.padding(4.dp)) { Picture(e.s("thumb"), "still", "", 16f / 9); Text(e.s("title"), maxLines = 1, overflow = TextOverflow.Ellipsis) } } } }
        if (Api.me?.optBoolean("owner") == true && Api.me?.optBoolean("backtrackarr") == true && (c.type == "movie" || c.type == "show")) item(key = "autodelete") { AutoDeleteBox(c.key, c.title, c.type == "movie") }
        if (Api.me?.optBoolean("owner") == true) item { ArrTitleBox(c.key) }
        val like = more.cards("similar"); if (like.isNotEmpty()) item { Spacer(Modifier.height(14.dp)); Shelf("More like this", like) }
    }
    if (adding) AddToList(c) { adding = false }
    if (asking) AskDialog("download", c.title + if (c.year > 0) " (${c.year})" else "", "Another version, a better copy, missing episodes, subtitles…") { asking = false }
    if (editing) EditTitle(key, c.title) { editing = false }
    if (files) AlertDialog({ files = false }, { TextButton({ files = false }) { Text("Close") } }, title = { Text("Files of ${c.title}") }, text = { Column(Modifier.verticalScroll(rememberScrollState())) { d.list("files").forEach { f -> Head(f.s("title"), Modifier.padding(top = 10.dp)); if (f.optLong("size") > 0) Dim(android.text.format.Formatter.formatFileSize(context, f.optLong("size"))); f.list("streams").forEach { Text(it.s("kind") + ": " + it.s("title")) } } } })
}

fun time(s: Long): String = DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(s * 1000))
fun day(s: Long): String = SimpleDateFormat("EEEE, MMMM d", Locale.getDefault()).format(Date(s * 1000))


@Composable
fun PhotosPage(q: Pair<String, String>) {
    val whole = remember(q) { Whole.of<JSONObject>("photos|$q") }
    LaunchedEffect(q, Api.changes) { whole.ask("photos", mapOf(q), { it }); whole.keepLoading() }
    PhotoGrid(whole) { if (whole.total == 0) Dim("This album is empty.") }
}

@Composable
fun ArrPage() {
    var form by remember { mutableStateOf<JSONObject?>(null) }
    Loading("arr", { Api.getAll("arr").objects() }) { all ->
        LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            all.sortedByDescending { it.optBoolean("connected") }.forEach { a ->
                val name = arrName(a); val on = a.optBoolean("connected")
                item { Row(Modifier.fillMaxWidth().padding(top = 12.dp), verticalAlignment = Alignment.CenterVertically) { Head(name, Modifier.weight(1f)); OutlinedButton({ form = a }, Modifier.focusRing().semantics { contentDescription = if (on) "Change $name" else "Connect $name" }) { Text(if (on) "Change name or connection" else "Connect") } } }
                if (a.s("error").isNotEmpty()) item { Text(a.s("error"), color = MaterialTheme.colorScheme.error) }
                items(a.strings("health") + a.strings("facts") + listOf(a.optInt("missing")).filter { it > 0 }.map { "$it missing" }) { Text(it) }
                if (on) item { ArrOrder(a, all.filter { it.optBoolean("connected") }) { form = it } }
                items(a.list("queue")) { j -> Column { Text(j.s("title"), maxLines = 2); LinearProgressIndicator({ j.optDouble("done", 0.0).toFloat().coerceIn(0f, 1f) }, Modifier.fillMaxWidth()); Dim(listOf(j.s("status"), if (j.s("left").isEmpty()) "" else j.s("left") + " left").filter { it.isNotEmpty() }.joinToString(" · ")) } }
            }
        }
    }
    form?.let { ArrForm(it) { form = null } }
}
private fun arrName(a: JSONObject) = a.s("title").ifEmpty { a.s("name").replaceFirstChar { it.uppercase() } }

/** Which copy gets new titles, the order, and another copy of the same app. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ArrOrder(a: JSONObject, on: List<JSONObject>, add: (JSONObject) -> Unit) = FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
    val names = on.map { it.s("name") }; val i = names.indexOf(a.s("name")); val name = arrName(a); val many = on.count { it.s("kind") == a.s("kind") } > 1 && a.optBoolean("canAdd")
    fun move(n: Int) { val l = names.toMutableList(); l.add(i + n, l.removeAt(i)); Api.run({ Api.changes++ }) { Api.post("arr/prefs", "order" to JSONArray(l)) } }
    if (many && a.optBoolean("default")) Dim("New titles go here", Modifier.align(Alignment.CenterVertically))
    else if (many) OutlinedButton({ Api.run({ Api.changes++ }) { Api.post("arr/prefs", "def" to JSONObject().put(a.s("kind"), a.s("name"))) } }, Modifier.focusRing()) { Text("Send new titles here") }
    if (on.size > 1) { TextButton({ move(-1) }, Modifier.focusRing().semantics { contentDescription = "Move $name up" }, enabled = i > 0) { Text("Up") }; TextButton({ move(1) }, Modifier.focusRing().semantics { contentDescription = "Move $name down" }, enabled = i < on.lastIndex) { Text("Down") } }
    if (a.s("next").isNotEmpty()) { val kind = a.s("kind").replaceFirstChar { it.uppercase() }; TextButton({ add(obj("name" to a.s("next"), "title" to "Another $kind", "connected" to false, "fresh" to true)) }, Modifier.focusRing()) { Text("Add another $kind") } }
}

@Composable
private fun ArrForm(a: JSONObject, close: () -> Unit) {
    val name = arrName(a); val on = a.optBoolean("connected")
    val fresh = a.optBoolean("fresh"); var called by remember { mutableStateOf(if (fresh) "" else name) }
    var address by remember { mutableStateOf(a.s("url")) }; var key by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }; var problem by remember { mutableStateOf("") }
    fun send(url: String, done: String) { busy = true; problem = ""; Api.scope.launch { try { val b = obj("name" to a.s("name"), "url" to url, "key" to if (url.isEmpty()) "" else key); if (url.isNotEmpty() && called.isNotBlank() && called.trim() != name) b.put("title", called.trim()); Api.post("arr/connect", b); Api.notice = done; Api.changes++; close() } catch (e: java.io.IOException) { problem = e.message ?: "That didn’t work." } finally { busy = false } } }
    Sheet(name, close, "Save" to { send(address.trim(), "$name is connected.") }, address.isNotBlank() && !busy) {
        Column(Modifier.verticalScroll(rememberScrollState()).widthIn(max = 640.dp), Arrangement.spacedBy(10.dp)) {
            Dim("The API key is in $name under Settings, General. It’s kept by your Frontarr server.")
            OutlinedTextField(called, { called = it.take(40) }, Modifier.fillMaxWidth(), label = { Text("Name, such as Radarr 4K") }, singleLine = true)
            OutlinedTextField(address, { address = it }, Modifier.fillMaxWidth(), label = { Text("Address, such as http://192.168.1.20:8989") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false))
            OutlinedTextField(key, { key = it }, Modifier.fillMaxWidth(), label = { Text(if (on) "API key (saved; needed again for a new address)" else "API key") }, singleLine = true, visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false))
            if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
            if (on) OutlinedButton({ send("", "$name was disconnected.") }, Modifier.focusRing(), enabled = !busy) { Text("Disconnect") }
        }
    }
}

/** Things to move up and down and to show or hide: the menu, and the rows on Home. */
private fun LazyListScope.arranger(setting: String, all: List<Pair<String, String>>, hidden: List<String>, always: Set<String> = setOf()) = itemsIndexed(all, key = { _, p -> setting + p.first }) { i, (id, title) ->
    fun keep(f: (JSONObject) -> Unit) = Api.keep(setting, (Api.settings.optJSONObject(setting) ?: JSONObject()).copy().also(f))
    // Home's rows keep the place of a row that is empty today (HomeOrder); the menu saves the list as it stands.
    fun move(n: Int) = keep { val ids = all.map { p -> p.first }; it.put("order", JSONArray((if (setting == "home") HomeOrder.moved(ids, it.strings("order"), id, n) else null) ?: ids.toMutableList().also { l -> l.add(i + n, l.removeAt(i)) })) }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(title, Modifier.weight(1f))
        TextButton({ move(-1) }, Modifier.focusRing().semantics { contentDescription = "Move $title up" }, enabled = i > 0) { Text("Up") }
        TextButton({ move(1) }, Modifier.focusRing().semantics { contentDescription = "Move $title down" }, enabled = i < all.lastIndex) { Text("Down") }
        Switch(id !in hidden, { on -> keep { it.put("hidden", JSONArray(if (on) hidden - id else hidden + id)) } }, Modifier.focusRing().semantics { contentDescription = "Show $title" }, enabled = id !in always)
    }
}

@Composable
fun SettingsPage() {
    var servers by remember { mutableStateOf<List<JSONObject>?>(null) }
    LaunchedEffect(Unit) { runCatching { servers = Api.getAll("servers").objects() } }
    val st = Api.settings; val pad = Modifier.padding(vertical = 6.dp)
    val home = st.optJSONObject("home") ?: JSONObject(); val homeOrder = home.strings("order")
    var titles by remember { mutableStateOf<List<String>>(listOf()) }
    LaunchedEffect(Unit) { runCatching { titles = Api.get("home").list("rows").map { it.s("title") } } }
    val rows = HomeOrder.arranged(titles, homeOrder).map { it to it }
    val all = allPlaces(); val hidden = (st.optJSONObject("side") ?: JSONObject()).strings("hidden")
    val owner = Api.me?.optBoolean("owner") == true
    LazyColumn(Modifier.widthIn(max = 720.dp), contentPadding = PaddingValues(16.dp)) {
        item {
            SettingsGroup("Account and sign-in", first = true)
            Text("Signed in as " + (Api.me?.s("name")?.let(Api::person) ?: "") + " on " + (Api.me?.s("server") ?: ""))
            Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Api.who = true }, Modifier.focusRing()) { Text("Accounts") }; OutlinedButton({ Api.signOut() }, Modifier.focusRing()) { Text("Sign out") } }
            Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Api.moving = true }, Modifier.focusRing()) { Text("Use another server") } }
            Head("Servers", pad)
            servers?.forEach { s -> Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text(s.s("name"), Modifier.weight(1f)); if (s.optBoolean("main")) Dim("Main") else OutlinedButton({ Api.run { Api.post("servers", "id" to s.s("id"), "add" to !s.optBoolean("added")); servers = Api.getAll("servers").objects() } }, Modifier.focusRing()) { Text(if (s.optBoolean("added")) "Remove" else "Add") } } } ?: Dim("Asking Plex…")
            SettingsGroup("Appearance")
            ThemePicker(st.s("theme").ifEmpty { "plum" })
            OwnThemeRows()
            Choice("Poster size", listOf("100" to "Small", "150" to "Medium", "200" to "Large", "260" to "Very large"), "${st.optInt("posters", 150)}", show = true) { Api.keep("posters", it.toInt()) }
            Choice("Language", listOf("auto" to "Same as this device") + Tr.langs, Tr.choice, show = true) { Tr.choose(it) }
            Dim("The words in Frontarr’s own screens. Names of films and shows stay as they are.")
            SettingsGroup("Playback")
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text("Play the next one by itself", Modifier.weight(1f)); Switch(st.optBoolean("autoplay", true), { Api.keep("autoplay", it) }, Modifier.focusRing().named("Play the next one by itself")) }
            Choice("Video quality", qualities, st.s("quality"), show = true) { Api.keep("quality", it) }
            Choice("Music quality", musicQualities, st.s("musicQuality"), show = true) { Api.keep("musicQuality", it) }
            Choice("Music loudness", musicLoudness, st.s("evenMusic").ifEmpty { "off" }, show = true) { Api.keep("evenMusic", it) }
            Choice("Sleep timer", Sleep.choices, Sleep.choice, show = true) { Sleep.set(it) }
            Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Keys.help = true }, Modifier.focusRing()) { Text("Keys, remote and controller") } }
            SettingsGroup("Downloads and offline copy")
            Dim("For films and episodes you keep on this phone to watch with no connection.")
            QualityChoice()
            Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Keys.go = "downloads" }, Modifier.focusRing()) { Text("Open Downloads") } }
            SettingsGroup("Menu")
            Dim("The menu is in groups. Move an entry anywhere, also into another group, move whole groups, hide or rename entries with Edit menu, at the bottom of the menu. It’s the same on all your devices.")
            // What was hidden from the menu can still be opened from here, and shown again.
            val off = menuLayout(all).hidden.mapNotNull { id -> all.firstOrNull { it.id == id } }
            if (off.isNotEmpty()) Dim("Hidden from the menu:")
            off.forEach { p -> Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text(p.title, Modifier.weight(1f)); TextButton({ Keys.go = p.id }, Modifier.focusRing().semantics { contentDescription = "Open ${p.title}" }) { Text("Open") }; TextButton({ keepSide { it.put("hidden", JSONArray(hidden - p.id)) } }, Modifier.focusRing().semantics { contentDescription = "Show ${p.title} in the menu" }) { Text("Show") } } }
        }
        if (rows.isNotEmpty()) {
            item { Head("Home", pad); Dim("The rows on your Home page. A row on Home also has Move this row up and Move this row down under Change. Open any playlist or collection to add it here.") }
            arranger("home", rows, home.strings("hidden"))
        }
        item {
            SettingsGroup("Notifications")
            if (Center.notices) {
                var phone by remember { mutableStateOf(Center.phoneOn()) }
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text("Show BackTrackarr’s notices on this phone", Modifier.weight(1f)); Switch(phone, { phone = it; Api.prefs.edit().putBoolean("btNotices", it).putLong("btNoticeLast", -1).apply() }, Modifier.focusRing().named("Show BackTrackarr’s notices on this phone")) }
                Dim("Off by default. Only new notices show, about every 15 minutes.")
                Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Keys.go = "notices" }, Modifier.focusRing()) { Text("Open Notices") } }
            } else Dim("Notices come from BackTrackarr. There are none to set up while it isn’t connected.")
            if (owner) Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Keys.go = "hooks" }, Modifier.focusRing()) { Text("Set up webhooks") } }
            DiscordStatus(pad)
            SettingsGroup("Lock and PIN")
            if (Lock.info != null) {
                Dim("A PIN or password before anyone can use Frontarr as you. " + if (Lock.on) "It’s on." else "It’s off.")
                Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Lock.settings = true }, Modifier.focusRing()) { Text("Lock…") } }
            } else Dim("The lock can’t be set up while Frontarr can’t be reached.")
            SettingsGroup("Connections")
            Dim("Refresh Frontarr reads Plex again, so every screen shows how things are now. Nothing is scanned.")
            Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Api.freshening = true }, Modifier.focusRing()) { Text("Refresh Frontarr") } }
            if (owner) { Dim("Sonarr, Radarr, BackTrackarr and the other apps Frontarr talks to."); Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ Keys.go = "arr" }, Modifier.focusRing()) { Text("Open Connections") } } }
        }
        item { FrontarrAddresses(pad) }
        if (owner) item { PlexAddresses(pad) }
        item {
            SettingsGroup("About")
            Text("Frontarr for Android " + WhatsNew.VERSION)
            Dim("Frontarr at " + Api.server + when (Api.server) { "" -> ""; Api.home -> " (the home address)"; Api.away -> " (the away address)"; else -> "" })
            Row(pad, Arrangement.spacedBy(8.dp)) { OutlinedButton({ WhatsNew.open = true }, Modifier.focusRing()) { Text("What’s new") } }
        }
    }
}

/** The heading of one of the nine sections of Settings: a line above it, except over the first. */
@Composable
private fun SettingsGroup(title: String, first: Boolean = false) {
    if (!first) HorizontalDivider(Modifier.padding(top = 18.dp))
    Text(title, Modifier.padding(top = if (first) 0.dp else 14.dp, bottom = 6.dp).semantics { heading() }, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
}
