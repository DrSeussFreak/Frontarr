package com.drseussfreak.frontarr

import androidx.compose.foundation.*
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject

// Home rows with their own poster size, filters and sorting (Change, beside
// the row), and the sidebar arranged in place (Edit sidebar). Kept per person
// on the server, so web, Mac and Android agree.

val rowSizes = listOf(Triple("s", "Small", .7f), Triple("m", "Medium", 1f), Triple("l", "Large", 1.4f), Triple("xl", "Very large", 1.9f))
val rowSorts = listOf("" to "As it comes", "added" to "Newest added", "title" to "Title", "year" to "Year", "released" to "Release date", "audienceRating" to "Rating", "lastWatched" to "Last watched", "runtime" to "Length")
private var genreCache: List<String>? = null

fun rowOpt(title: String): JSONObject = Api.settings.optJSONObject("home")?.optJSONObject("rows")?.optJSONObject(title) ?: JSONObject()

@Composable
fun HomeShelf(row: JSONObject) {
    val title = row.s("title")
    var cards by remember(row) { mutableStateOf(row.cards("cards")) }
    var total by remember(row) { mutableIntStateOf(row.optInt("total", cards.size)) }
    var loading by remember { mutableStateOf(false) }
    var changing by remember { mutableStateOf(false) }
    val o = rowOpt(title)
    val size = posterSize() * (rowSizes.firstOrNull { it.first == o.s("size").ifEmpty { "m" } }?.third ?: 1f)
    val list = rememberLazyListState()
    fun more() { if (loading || cards.size >= total) return; loading = true; Api.run({ loading = false }) { try { val d = Api.get("home/row", "title" to title, "offset" to cards.size.toString()); cards = cards + d.cards("cards"); total = d.optInt("total", total) } finally { loading = false } } }
    val near by remember { derivedStateOf { (list.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0) >= cards.size - 6 } }
    LaunchedEffect(near, cards.size) { if (near) more() }
    CompositionLocalProvider(LocalRow provides title, LocalRowChange provides if (Tv.on) ({ changing = true }) else null) { Column(Modifier.padding(bottom = 18.dp)) {
        Row(Modifier.fillMaxWidth().padding(16.dp, 0.dp, 4.dp, 0.dp), verticalAlignment = Alignment.CenterVertically) {
            Head(title, Modifier.weight(1f, fill = false))
            Text(says(o), Modifier.weight(1f).padding(start = 10.dp), color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall)
            if (!Tv.on) TextButton({ changing = true }, Modifier.focusRing().semantics { contentDescription = "Change the row $title" }) { Text("Change") }
        }
        LazyRow(state = list, contentPadding = PaddingValues(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            itemsIndexed(cards, key = { i, c -> "$i${c.key}" }) { _, c -> Poster(c, Modifier.width(size), title == "Continue watching" || title == "Continue listening", title == "Up next") }
            // The rest of the row, not loaded yet, so the scroll bar is right.
            if (total > cards.size) item { Spacer(Modifier.width((size + 6.dp) * (total - cards.size).coerceAtMost(2000))) }
        }
    } }
    if (changing) RowChoices(title, { changing = false }) { r -> r?.let { cards = it.cards("cards"); total = it.optInt("total", cards.size) } ?: run { cards = listOf(); total = 0 } }
}

private fun says(o: JSONObject): String {
    val lib = o.s("library").takeIf { it.isNotEmpty() }?.let { id -> Api.me?.list("sections")?.firstOrNull { it.s("id") == id }?.s("title") }
    return listOfNotNull(if (o.optBoolean("unwatched")) "unwatched" else null, o.s("genre").ifEmpty { null }, o.s("decade").ifEmpty { null }?.let { it + "s" }, lib,
        rowSorts.firstOrNull { it.first == o.s("sort") && it.first.isNotEmpty() }?.second?.lowercase()).joinToString(" · ")
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RowChoices(title: String, close: () -> Unit, got: (JSONObject?) -> Unit) {
    var genres by remember { mutableStateOf(genreCache ?: listOf()) }
    LaunchedEffect(Unit) { if (genreCache == null) runCatching { genreCache = Api.getAll("home/genres").strings(); genres = genreCache!! } }
    val o = rowOpt(title)
    fun apply(change: (JSONObject) -> Unit) {
        val n = o.copy().also(change)
        val keys = n.keys().asSequence().toList()
        for (k in keys) { val v = n.opt(k); if (v == "" || v == false || v == null || v == JSONObject.NULL) n.remove(k) }
        Api.run { val r = Api.post("home/row", n.copy().put("title", title)); r.optJSONObject("prefs")?.let { Api.settings = it }; got(r.optJSONObject("row")) }
    }
    AlertDialog(close, confirmButton = { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text(title) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Poster size", fontWeight = FontWeight.Bold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { rowSizes.forEach { (k, t, _) -> FilterChip(o.s("size").ifEmpty { "m" } == k, { apply { it.put("size", if (k == "m") "" else k) } }, { Text(t) }, Modifier.focusRing()) } }
            Text("Show only", fontWeight = FontWeight.Bold)
            Row(verticalAlignment = Alignment.CenterVertically) { Checkbox(o.optBoolean("unwatched"), { on -> apply { it.put("unwatched", on) } }, Modifier.focusRing()); Text("Not watched yet") }
            Choice("Genre", listOf("" to "Any genre") + genres.map { it to it }, o.s("genre"), show = true) { v -> apply { it.put("genre", v) } }
            Choice("Decade", listOf("" to "Any decade") + (2020 downTo 1900 step 10).map { "$it" to "${it}s" }, o.s("decade"), show = true) { v -> apply { it.put("decade", v) } }
            Choice("Library", listOf("" to "Any library") + (Api.me?.list("sections") ?: listOf()).filter { it.s("type") != "photo" }.map { it.s("id") to it.s("title") }, o.s("library"), show = true) { v -> apply { it.put("library", v) } }
            Text("Sorted by", fontWeight = FontWeight.Bold)
            Choice("", rowSorts, o.s("sort"), show = true) { v -> apply { it.put("sort", v) } }
            Row(verticalAlignment = Alignment.CenterVertically) { Checkbox(o.optBoolean("desc"), { on -> apply { it.put("desc", on) } }, Modifier.focusRing()); Text("Reverse the order") }
            OutlinedButton({ apply { n -> n.keys().asSequence().toList().forEach { n.remove(it) } }; close() }, Modifier.focusRing()) { Text("Put this row back as it was") }
            OutlinedButton({
                val h = (Api.settings.optJSONObject("home") ?: JSONObject()).copy()
                h.put("hidden", JSONArray(h.strings("hidden") + title)); Api.keep("home", h); Api.notice = "“$title” is hidden. Bring it back in Settings, under Home."; close()
            }, Modifier.focusRing()) { Text("Hide this row") }
        }
    })
}

// ---- the sidebar ----

fun sideNow(): JSONObject = (Api.settings.optJSONObject("side") ?: JSONObject()).copy()
fun keepSide(f: (JSONObject) -> Unit) = Api.keep("side", sideNow().also(f))

/** What the menu shows: items under a folded group are left out. */
fun shownPlaces(): List<Place> {
    val shut = sideNow().strings("closed"); var closed = false
    return places().filter { p -> when (p.kind) { "divider" -> { closed = false; true }; "group" -> { closed = p.id in shut; true }; else -> p.id == "settings" || !closed } }
}

/** The menu while it's being arranged: long-press ⠿ and drag (a line shows where it lands), or use the arrows. */
@Composable
fun SideEditor(done: () -> Unit) {
    val side = sideNow(); val all = allPlaces(); val hidden = side.strings("hidden")
    val shown = all.filter { it.id == "settings" || it.id !in hidden }
    var dragging by remember { mutableStateOf<String?>(null) }
    var dy by remember { mutableFloatStateOf(0f) }
    val rowPx = with(LocalDensity.current) { 56.dp.toPx() }
    val from = shown.indexOfFirst { it.id == dragging }
    val to = if (from < 0) -1 else (from + Math.round(dy / rowPx)).coerceIn(0, shown.size - 1)
    fun move(id: String, at: Int) = keepSide { s ->
        val ids = shown.map { it.id }.toMutableList(); val i = ids.indexOf(id); ids.removeAt(i); ids.add(at.coerceIn(0, ids.size), id)
        s.put("order", JSONArray(ids + all.map { it.id }.filter { it !in ids }))
    }
    fun add(kind: String) = keepSide { s ->
        val id = (if (kind == "group") "g:" else "d:") + java.util.UUID.randomUUID().toString().take(6)
        val extra = s.optJSONArray("extra") ?: JSONArray(); extra.put(JSONObject().put("id", id).put("kind", kind).put("title", if (kind == "group") "New group" else ""))
        s.put("extra", extra).put("order", JSONArray(all.map { it.id }.filter { it != "settings" } + id + "settings"))
        Api.notice = if (kind == "group") "Group added at the bottom. Name it, then drag items under it." else "Divider added at the bottom. Drag it where you want it."
    }
    // The menu it sits in does the scrolling: a second scroller in there has no height to fill, and the app stopped.
    Column(Modifier.width(300.dp).padding(10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text("Long-press ⠿ and drag, or use the arrows.", Modifier.padding(6.dp), style = MaterialTheme.typography.bodySmall)
        shown.forEachIndexed { i, p ->
            val line = MaterialTheme.colorScheme.primary
            Row(Modifier.fillMaxWidth().height(54.dp).clip(MaterialTheme.shapes.medium).background(if (p.id == dragging) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surface)
                .border(2.dp, if (to == i && from != i) line else Color.Transparent, MaterialTheme.shapes.medium).padding(horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Text("⠿", Modifier.padding(8.dp).pointerInput(p.id) {
                    detectDragGesturesAfterLongPress(onDragStart = { dragging = p.id; dy = 0f }, onDragEnd = { val t = to; val id = dragging; dragging = null; if (id != null && t >= 0) move(id, t) }, onDragCancel = { dragging = null }) { c, d -> c.consume(); dy += d.y }
                }.semantics { contentDescription = "Drag to move" })
                if (p.kind == "divider") Text("— divider —", Modifier.weight(1f), color = MaterialTheme.colorScheme.onSurfaceVariant)
                else {
                    var name by remember(p.id, p.title) { mutableStateOf(p.title) }
                    BasicTextFieldLine(name, Modifier.weight(1f)) { v -> name = v; keepSide { s ->
                        if (p.kind == "group") { val e = s.optJSONArray("extra") ?: JSONArray(); for (j in 0 until e.length()) e.optJSONObject(j)?.let { if (it.s("id") == p.id) it.put("title", v) } }
                        else s.put("names", (s.optJSONObject("names") ?: JSONObject()).put(p.id, v))
                    } }
                }
                TextButton({ move(p.id, i - 1) }, Modifier.focusRing(), enabled = i > 0) { Text("↑") }
                TextButton({ move(p.id, i + 1) }, Modifier.focusRing(), enabled = i < shown.size - 1) { Text("↓") }
                if (p.id != "settings") TextButton({ keepSide { s ->
                    when { p.kind.isNotEmpty() -> s.put("extra", JSONArray(s.list("extra").filter { it.s("id") != p.id })); p.list != null -> s.put("pins", JSONArray(s.list("pins").filter { it.s("id") != p.id })); else -> s.put("hidden", JSONArray(hidden + p.id)) }
                } }, Modifier.focusRing()) { Text(if (p.kind.isNotEmpty() || p.list != null) "✕" else "Hide") }
            }
        }
        if (hidden.isNotEmpty()) {
            Head("Hidden", Modifier.padding(6.dp, 12.dp, 6.dp, 4.dp))
            all.filter { it.id != "settings" && it.id in hidden }.forEach { p -> Row(Modifier.fillMaxWidth().padding(horizontal = 6.dp), verticalAlignment = Alignment.CenterVertically) { Text(p.title, Modifier.weight(1f)); TextButton({ keepSide { it.put("hidden", JSONArray(hidden - p.id)) } }, Modifier.focusRing()) { Text("Show") } } }
        }
        Row { TextButton({ add("group") }, Modifier.focusRing()) { Text("＋ Group") }; TextButton({ add("divider") }, Modifier.focusRing()) { Text("＋ Divider") } }
        Row {
            TextButton({ Api.keep("side", JSONObject()) }, Modifier.focusRing()) { Text("Reset") }
            Button(done, Modifier.focusRing()) { Text("Done") }
        }
    }
}

@Composable
private fun BasicTextFieldLine(value: String, modifier: Modifier, change: (String) -> Unit) =
    OutlinedTextField(value, change, modifier.height(52.dp), singleLine = true, textStyle = MaterialTheme.typography.bodyMedium)
