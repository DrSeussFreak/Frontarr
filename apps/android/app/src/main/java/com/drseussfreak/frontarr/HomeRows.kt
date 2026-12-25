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
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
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
    fun more() { if (loading || cards.size >= total) return; loading = true; Api.scope.launch {
        // One that fails is asked for again.
        for (w in Whole.waits) { try { val at = cards.size; val d = Api.get("home/row", "title" to title, "offset" to "$at"); if (at == cards.size) { cards = cards + d.cards("cards"); total = if (d.list("cards").isEmpty()) cards.size else d.optInt("total", total) }; break } catch (e: java.io.IOException) { delay(w) } }
        loading = false
    } }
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

// Which groups are folded is one of the person's settings ("menuShut": when it changed, and the groups), so it is
// the same in every app. With no server it is kept and sent later, like any setting; the server keeps the newest.
private fun shutNow(at: Long, shut: List<String>) = Api.keep("menuShut", JSONObject().put("at", at).put("shut", JSONArray(shut)))
fun menuShut(): List<String> = MenuGroups.shutOf(Api.settings.optJSONObject("menuShut")?.takeIf { it.optJSONArray("shut") != null }?.strings("shut"))
fun menuFold(group: String) = shutNow(System.currentTimeMillis(), MenuGroups.folded(menuShut(), group))
/** Once after the update: the folds this device kept for itself go to the server (at 1: only if it has none yet), then the note is dropped. */
fun menuCarry() {
    val key = "menuShut:" + (Api.me?.s("name") ?: ""); val kept = Api.prefs.getString(key, null) ?: return
    MenuGroups.carry(kept, Api.settings.has("menuShut"))?.let { shutNow(1, it) }
    Api.prefs.edit().remove(key).apply()
}

/** The menu while it's being arranged: an entry moves inside its own group. Long-press ⠿ and drag (a line shows where it lands), or use the arrows. */
@Composable
fun SideEditor(done: () -> Unit) {
    val side = sideNow(); val all = allPlaces(); val lay = menuLayout(all); val by = all.associateBy { it.id }; val hidden = side.strings("hidden")
    var dragging by remember { mutableStateOf<String?>(null) }
    var dy by remember { mutableFloatStateOf(0f) }
    val rowPx = with(LocalDensity.current) { 56.dp.toPx() }
    fun move(id: String, target: String, after: Boolean) { MenuGroups.moved(all.map(::menuEntry), side.strings("order"), Api.me?.optBoolean("owner") == true, id, target, after)?.let { o -> keepSide { it.put("order", JSONArray(o)) } } }
    // The menu it sits in does the scrolling: a second scroller in there has no height to fill, and the app stopped.
    Column(Modifier.width(300.dp).padding(10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text("Long-press ⠿ and drag, or use the arrows, to move an entry inside its group. Settings always stays at the bottom.", Modifier.padding(6.dp), style = MaterialTheme.typography.bodySmall)
        (listOf("At the top" to lay.top) + lay.groups.map { it.title to it.items }).filter { it.second.isNotEmpty() }.forEach { (title, ids) ->
            Head(title, Modifier.padding(6.dp, 12.dp, 6.dp, 4.dp))
            val from = ids.indexOf(dragging)
            val to = if (from < 0) -1 else (from + Math.round(dy / rowPx)).coerceIn(0, ids.size - 1)
            ids.forEachIndexed { i, id -> val p = by[id] ?: return@forEachIndexed
                val line = MaterialTheme.colorScheme.primary
                Row(Modifier.fillMaxWidth().height(54.dp).clip(MaterialTheme.shapes.medium).background(if (p.id == dragging) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surface)
                    .border(2.dp, if (to == i && from != i) line else Color.Transparent, MaterialTheme.shapes.medium).padding(horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("⠿", Modifier.padding(8.dp).pointerInput(p.id, ids) {
                        detectDragGesturesAfterLongPress(onDragStart = { dragging = p.id; dy = 0f }, onDragEnd = { val f = ids.indexOf(dragging); val t = if (f < 0) -1 else (f + Math.round(dy / rowPx)).coerceIn(0, ids.size - 1); val d = dragging; dragging = null; if (d != null && t >= 0 && t != f) move(d, ids[t], t > f) }, onDragCancel = { dragging = null }) { c, d -> c.consume(); dy += d.y }
                    }.semantics { contentDescription = "Drag to move" })
                    var name by remember(p.id, p.title) { mutableStateOf(p.title) }
                    BasicTextFieldLine(name, Modifier.weight(1f)) { v -> name = v; keepSide { s -> s.put("names", (s.optJSONObject("names") ?: JSONObject()).put(p.id, v)) } }
                    TextButton({ move(p.id, ids[i - 1], false) }, Modifier.focusRing().semantics { contentDescription = "Move ${p.title} up" }, enabled = i > 0) { Text("↑") }
                    TextButton({ move(p.id, ids[i + 1], true) }, Modifier.focusRing().semantics { contentDescription = "Move ${p.title} down" }, enabled = i < ids.size - 1) { Text("↓") }
                    TextButton({ keepSide { s -> if (p.list != null) s.put("pins", JSONArray(s.list("pins").filter { it.s("id") != p.id })) else s.put("hidden", JSONArray(hidden + p.id)) } }, Modifier.focusRing().semantics { contentDescription = (if (p.list != null) "Remove " else "Hide ") + p.title }) { Text(if (p.list != null) "✕" else "Hide") }
                }
            }
        }
        if (lay.hidden.isNotEmpty()) {
            Head("Hidden", Modifier.padding(6.dp, 12.dp, 6.dp, 4.dp))
            lay.hidden.mapNotNull { by[it] }.forEach { p -> Row(Modifier.fillMaxWidth().padding(horizontal = 6.dp), verticalAlignment = Alignment.CenterVertically) { Text(p.title, Modifier.weight(1f)); TextButton({ keepSide { it.put("hidden", JSONArray(hidden - p.id)) } }, Modifier.focusRing().semantics { contentDescription = "Show ${p.title}" }) { Text("Show") } } }
        }
        Row {
            TextButton({ Api.keep("side", JSONObject()); Api.notice = "The menu is back the way it came." }, Modifier.focusRing()) { Text("Reset") }
            Button(done, Modifier.focusRing()) { Text("Done") }
        }
    }
}

@Composable
private fun BasicTextFieldLine(value: String, modifier: Modifier, change: (String) -> Unit) =
    OutlinedTextField(value, change, modifier.height(52.dp), singleLine = true, textStyle = MaterialTheme.typography.bodyMedium)
