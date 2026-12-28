package com.drseussfreak.frontarr

import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.delay
import org.json.JSONArray
import org.json.JSONObject

private fun JSONObject.isSmart() = has("rules") && !isNull("rules") || s("plex").isNotEmpty() || s("kind") == "smart"
private fun JSONObject.inBT() = s("source") == "backtrackarr"
private fun JSONObject.onPlex() = s("source") != "own" && !inBT() && !optBoolean("edited")
/** Where a list lives: kept in BackTrackarr, on Plex, or only here. */
private fun JSONObject.whereNote() = if (inBT()) " · kept in BackTrackarr" else if (onPlex()) " · on Plex" else " · only in Frontarr"

/** A full page over the others, with a title and a way out. */
@Composable
fun Sheet(title: String, close: () -> Unit, save: Pair<String, () -> Unit>? = null, ok: Boolean = true, content: @Composable ColumnScope.() -> Unit) = Dialog(close, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
    Surface(Modifier.fillMaxSize()) {
        Column(Modifier.safeDrawingPadding().padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) { Text(title, Modifier.weight(1f), style = MaterialTheme.typography.titleLarge, maxLines = 2, overflow = TextOverflow.Ellipsis); TextButton(close, Modifier.focusRing()) { Text(if (save == null) "Close" else "Cancel") }; if (save != null) Button(save.second, Modifier.focusRing(), enabled = ok) { Text(save.first) } }
            Spacer(Modifier.height(10.dp)); content()
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ListsPage(kind: String) = Loading(kind to Live.lists, { Api.getAll("lists").objects() }) { all ->
    val mine = all.filter { it.s("kind") == kind }; val nav = LocalNav.current
    var find by rememberSaveable { mutableStateOf("") }; var section by rememberSaveable { mutableStateOf("") }; var making by remember { mutableStateOf("") }
    if (kind == "watchlist" && mine.isNotEmpty()) Column {
        // Plex's watchlist, and BackTrackarr's when it is connected.
        val ws = mine.sortedBy { it.inBT() }
        var pick by rememberSaveable { mutableIntStateOf(ws[0].optInt("id")) }
        if (ws.size > 1) Row(Modifier.padding(12.dp, 8.dp, 12.dp, 0.dp), Arrangement.spacedBy(8.dp)) {
            ws.forEach { w -> FilterChip(pick == w.optInt("id"), { pick = w.optInt("id") }, { Text(if (w.inBT()) "BackTrackarr" else "Plex") }, Modifier.focusRing()) }
        }
        key(pick) { ListScreen(pick) }
    }
    else LazyColumn(contentPadding = PaddingValues(12.dp)) {
        item {
            Row(Modifier.padding(bottom = 8.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                OutlinedTextField(find, { find = it }, Modifier.weight(1f), label = { Text("Find a list") }, singleLine = true)
                if (kind != "watchlist") Choice("New", if (kind == "collection") listOf("collection" to "Collection", "smart" to "Smart collection") else listOf("fixed" to "Playlist", "smart" to "Smart playlist"), "") { making = it }
            }
        }
        val names = mine.map { it.s("group") }.distinct(); if (section !in names) section = ""
        val l = mine.filter { it.s("name").contains(find, true) && (section.isEmpty() || it.s("group") == section) }
        if (names.size > 1) item { FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) { (listOf("") + names).forEach { n -> FilterChip(n == section, { section = n }, { Text((n.ifEmpty { "All" }) + " (" + (if (n.isEmpty()) mine.size else mine.count { it.s("group") == n }) + ")") }, Modifier.focusRing()) } } }
        if (l.isEmpty()) item { Dim(if (find.isEmpty()) "Nothing here yet. Lists from Plex arrive after your libraries are copied. You can also make one with New." else "No list with that name.") }
        l.groupBy { it.s("group") }.forEach { (g, part) ->
        item(key = "head$g") {
            fun go(mix: Boolean) = Api.run { val c = Api.getAll("lists/play", "kind" to kind, "group" to g).objects().map { it.card() }; nav.all(if (mix) c.shuffled() else c) }
            Row(Modifier.fillMaxWidth().padding(8.dp, 14.dp, 8.dp, 4.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                Head(g, Modifier.weight(1f))
                if (g != "Empty" && g != "Photos") { Button({ go(false) }, Modifier.focusRing().semantics { contentDescription = "Play all $g" }) { Text("Play all") }; OutlinedButton({ go(true) }, Modifier.focusRing().semantics { contentDescription = "Shuffle $g" }) { Text("Shuffle") } }
            }
        }
        items(part, key = { it.s("id") }) { x -> Row(Modifier.fillMaxWidth().focusRing().clickable { nav.open(ListPage(x.optInt("id"), x.s("name"))) }.padding(8.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { Picture(x.cards("cards").firstOrNull()?.picture ?: "", ratio = 1f, modifier = Modifier.width(52.dp)); Column { Text(x.s("name"), fontWeight = FontWeight.Medium); Dim(count(x.optInt("count"), "title") + x.whereNote()) } } }
        }
    }
    if (making == "smart") SmartEditor(smart("movie").put("rules", JSONArray(listOf(obj("field" to "watched", "op" to "is", "value" to "no")))), if (kind == "collection") "collection" else "smart") { making = "" }
    else if (making.isNotEmpty()) NewList(making) { making = "" }
}

@Composable
fun PlexChoice(on: Boolean, changing: Boolean = false, set: (Boolean) -> Unit) = Choice("Keep it", listOf("1" to if (changing) "on Plex too" else "on Plex, for every Plex app", "" to "only in Frontarr"), if (on) "1" else "", show = true) { set(it.isNotEmpty()) }

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ListScreen(id: Int) {
    val whole = remember(id) { Whole.of<Card>("list|$id") }; val rows = rememberLazyListState(); val grid = rememberLazyGridState()
    var fresh by remember { mutableIntStateOf(0) }; val pick = remember(id) { Picking() }
    Loading(Triple(id, fresh, Live.lists), {
        suspend fun page() = Api.any("list/$id", mapOf("whole" to "1"))
        fun begin(d: JSONObject) = Whole.begin(d, whole.size, JSONObject::card, "list/$id", mapOf())
        val d = page(); whole.start = { begin(page()) }; whole.take { begin(d) }; d
    }) { p ->
        val l = p.optJSONObject("list")!!; val nav = LocalNav.current; val plain = !l.isSmart() && (l.s("kind") != "watchlist" || l.inBT())
        val ruled = l.has("rules") && !l.isNull("rules"); val some = if (p.has("plays")) p.optBoolean("plays") else whole.count > 0; val place = p.s("place"); val atEnd = p.optBoolean("end")
        val left = if (p.has("out")) p.cards("out") else listOf(); var lastOut by remember { mutableStateOf<Card?>(null) }
        var edit by rememberSaveable { mutableStateOf(false) }; var adding by remember { mutableStateOf(false) }; var rules by remember { mutableStateOf(false) }; var name by remember { mutableStateOf<String?>(null) }; var deleting by remember { mutableStateOf(false) }; var busy by remember { mutableStateOf(false) }
        // How the server knows the title at a place: a list can hold one more than once.
        suspend fun spot(i: Int): JSONObject { val c = whole.sure(i) ?: throw Failure("That title didn’t load. Try again in a moment."); return obj("key" to c.key, "nth" to if (c.nth > 0) c.nth else whole.all?.take(i)?.count { it.key == c.key } ?: 0) }
        fun edit(b: suspend () -> JSONObject) { busy = true; Api.run { try { Api.post("list/$id/edit", b()) } finally { busy = false; fresh++ } } }
        fun change(b: JSONObject) = edit { b }
        // The page holds only what is on screen, so what plays is asked for: whole series and seasons as their episodes.
        fun playAll(mix: Boolean) = Api.run { val d = Api.get("list/$id"); val l = if (d.has("queue")) d.cards("queue") else d.cards("cards"); nav.all(if (mix) l.shuffled() else l) }
        val top: @Composable () -> Unit = {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    // Carries on from where this person is in the list; Play all keeps the list's order.
                    val n = p.optJSONObject("next")?.card()?.takeIf { it.type == "movie" || it.type == "episode" }
                    if (n != null) Button({ nav.play(n, from = id) }, Modifier.focusRing()) { Text((if (n.offset > 0) "Resume " else if (place.isNotEmpty()) "Carry on: " else "Play ") + if (n.type == "episode") n.heading + " · " + n.detail else n.heading) }
                    if (n != null) OutlinedButton({ playAll(false) }, Modifier.focusRing()) { Text("Play all") }
                    else Button({ playAll(false) }, Modifier.focusRing(), enabled = some) { Text("Play all") }
                    OutlinedButton({ playAll(true) }, Modifier.focusRing(), enabled = some) { Text("Shuffle") }
                    if (ruled) { val on = l.optJSONObject("rules")?.optBoolean("unwatched") == true; FilterChip(on, { change(obj("op" to "unwatched", "on" to !on)) }, { Text("Only unwatched") }, Modifier.focusRing()) }
                    if (plain || ruled && whole.count > 0) OutlinedButton({ pick.stop(); edit = !edit }, Modifier.focusRing()) { Text(if (edit) "Done" else if (ruled) "Arrange or leave out" else "Edit") }
                    if (edit && !ruled) OutlinedButton({ adding = true }, Modifier.focusRing()) { Text("Add titles") }
                    if (!edit) SelectButton(pick, whole)
                    val home = p.optBoolean("home")
                    val pinID = "pin:list:$id"; val pinned = sideNow().list("pins").any { it.s("id") == pinID }
                    // The rest is under More, in the same order as the web and the Mac.
                    Choice("More", buildList {
                        if (!atEnd && (place.isNotEmpty() || p.optBoolean("again"))) add("start" to "Start over")
                        if (l.has("rules") && !l.isNull("rules")) add("rules" to "Edit rules")
                        add("home" to if (home) "Take off Home" else "Show on Home"); add("pin" to if (pinned) "Unpin from menu" else "Pin to menu")
                        if (l.s("kind") != "watchlist" && !l.inBT()) { add("rename" to "Rename"); add("delete" to if (l.s("source") == "own") "Delete" else "Delete from Plex") }
                    }, "") {
                        when (it) {
                            "start" -> change(obj("op" to "startover")); "rules" -> rules = true; "rename" -> name = l.s("name"); "delete" -> deleting = true
                            "home" -> Api.run({ fresh++; Api.changes++ }) { val r = Api.post("list/$id/home", "on" to !home); r.optJSONObject("prefs")?.let { Api.settings = it }; Api.notice = "“${l.s("name")}” is ${if (home) "off" else "on"} Home." }
                            "pin" -> { keepSide { s -> s.put("pins", org.json.JSONArray(if (pinned) s.list("pins").filter { it.s("id") != pinID } else s.list("pins") + org.json.JSONObject().put("id", pinID).put("href", "#/list/$id").put("title", l.s("name")).put("icon", if (l.s("kind") == "collection") "stack" else "list"))) }; Api.notice = if (pinned) "“${l.s("name")}” is off the menu." else "“${l.s("name")}” is in the menu. Move it with Edit menu." }
                        }
                    }
                }
                Dim(count(whole.count, "title") + l.whereNote() + if (l.inBT()) ". Rename or delete it in BackTrackarr." else ""); if (l.s("note").isNotEmpty()) Dim(l.s("note"))
                p.optJSONObject("counts")?.let { c -> if (c.optInt("watched") + c.optInt("out") > 0) Dim(listOf("${c.optInt("shown")} shown", if (c.optInt("watched") > 0) "${c.optInt("watched")} watched and hidden" else "", if (c.optInt("out") > 0) "${c.optInt("out")} left out" else "").filter { it.isNotEmpty() }.joinToString(" · ")) }
                if (atEnd) Row(verticalAlignment = Alignment.CenterVertically) { Text("You’ve reached the end of this list.", Modifier.weight(1f)); Button({ change(obj("op" to "startover")) }, Modifier.focusRing()) { Text("Start over") } }
                lastOut?.let { c -> Row(verticalAlignment = Alignment.CenterVertically) { Text("Left out “${c.title}”.", Modifier.weight(1f)); TextButton({ lastOut = null; change(obj("op" to "back", "item" to obj("key" to c.key))) }, Modifier.focusRing()) { Text("Undo") } } }
                p.optJSONObject("mirror")?.let { m ->
                    var asking by remember { mutableStateOf(false) }
                    when {
                        m.optBoolean("gone") -> { Text("The copy of this playlist on Plex was deleted in Plex."); Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Button({ change(obj("op" to "remake")) }, Modifier.focusRing()) { Text("Make it again") }; OutlinedButton({ change(obj("op" to "mirror", "on" to false)) }, Modifier.focusRing()) { Text("Stop keeping it on Plex") } } }
                        !m.optBoolean("on") -> Row(verticalAlignment = Alignment.CenterVertically) { Dim("Only in Frontarr."); TextButton({ change(obj("op" to "mirror", "on" to true)) }, Modifier.focusRing()) { Text("Keep it on Plex too") } }
                        else -> { Dim(if (m.optBoolean("made")) "Kept on Plex by Frontarr as “${l.s("name")} (Frontarr)”" + (if (m.optLong("at") > 0) ", updated " + java.text.DateFormat.getDateTimeInstance(java.text.DateFormat.MEDIUM, java.text.DateFormat.SHORT).format(java.util.Date(m.optLong("at") * 1000)) else "") + ". Other Plex apps play it in this order." else "Going on Plex in a moment."); TextButton({ asking = true }, Modifier.focusRing()) { Text("Stop keeping it on Plex") } }
                    }
                    if (m.s("note").isNotEmpty()) Dim(m.s("note"))
                    if (asking) AlertDialog({ asking = false }, { TextButton({ asking = false; change(obj("op" to "mirror", "on" to false)) }) { Text("Stop") } }, dismissButton = { TextButton({ asking = false }) { Text("Cancel") } }, title = { Text("Stop keeping “${l.s("name")}” on Plex?") }, text = { Text("The copy on Plex is deleted; the playlist stays here.") })
                }
                (p.optJSONObject("at")?.card() ?: whole.all?.firstOrNull { it.key == place })?.let { Dim("You were at “${if (it.type == "episode") it.heading + " · " + it.detail else it.title}”.") }
                if (edit && ruled) {
                    Dim("Move titles with Up and Down. A whole series moves as one. Moving makes this your own order.")
                    Choice("New titles go", listOf("" to "New titles go at the end", "start" to "New titles go at the start", "series" to "New titles go next to their series"), l.optJSONObject("rules")?.optString("newAt") ?: "", show = true) { change(obj("op" to "newAt", "at" to it)) }
                }
                if (!edit && left.isNotEmpty()) { Head("Left out"); left.forEach { c -> Row(verticalAlignment = Alignment.CenterVertically) { Text(c.spoken, Modifier.weight(1f)); TextButton({ change(obj("op" to "back", "item" to obj("key" to c.key))) }, Modifier.focusRing()) { Text("Bring back") } } } }
            }
        }
        if (edit) whole.Follow(rows)
        if (edit) LazyColumn(state = rows, contentPadding = PaddingValues(12.dp)) {
            item { top() }
            items(whole.count) { i ->
                val c = whole[i]
                if (c == null) Dim("Loading…", Modifier.padding(vertical = 14.dp)) else Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text(if (c.type == "episode") c.heading + " · " + c.detail else c.title, Modifier.weight(1f), maxLines = 2)
                    if (!l.inBT()) TextButton({ edit { obj("op" to "move", "item" to spot(i), "next" to spot(i - 1), "after" to false) } }, Modifier.focusRing().semantics { contentDescription = "Move ${c.title} up" }, enabled = i > 0 && !busy) { Text("Up") }
                    if (!l.inBT()) TextButton({ edit { obj("op" to "move", "item" to spot(i), "next" to spot(i + 1), "after" to true) } }, Modifier.focusRing().semantics { contentDescription = "Move ${c.title} down" }, enabled = i < whole.count - 1 && !busy) { Text("Down") }
                    if (ruled) TextButton({ lastOut = c; edit { obj("op" to "out", "item" to spot(i)) } }, Modifier.focusRing().semantics { contentDescription = "Leave ${c.title} out of this playlist" }, enabled = !busy) { Text("Leave out") }
                    else TextButton({ edit { obj("op" to "remove", "item" to spot(i)) } }, Modifier.focusRing().semantics { contentDescription = "Remove ${c.title}" }, enabled = !busy) { Text("Remove") }
                }
            }
        } else WholePosters(whole, grid, pick = pick) { top() }
        if (adding) Sheet("Add titles", { adding = false }) { Finder { change(obj("op" to "add", "keys" to JSONArray(listOf(it.key)))); Api.notice = "Added ${it.title}." } }
        if (rules) SmartEditor(l.optJSONObject("rules")!!.copy(), l.s("kind"), l) { rules = false }
        name?.let { n -> AlertDialog({ name = null }, { TextButton({ change(obj("op" to "rename", "name" to n)); name = null }) { Text("Save") } }, dismissButton = { TextButton({ name = null }) { Text("Cancel") } }, title = { Text("Rename") }, text = { OutlinedTextField(n, { name = it }, label = { Text("Name") }, singleLine = true) }) }
        if (deleting) AlertDialog({ deleting = false }, { TextButton({ deleting = false; Api.run({ Api.changes++; nav.back() }) { Api.post("list/$id/edit", "op" to "delete") } }) { Text("Delete") } }, dismissButton = { TextButton({ deleting = false }) { Text("Cancel") } }, title = { Text("Delete “${l.s("name")}”?") }, text = { Text((if (l.s("source") == "own") "" else "It disappears from every Plex app. ") + "This can’t be undone. The titles stay in your library.") })
    }
}

@Composable
fun Finder(pick: (Card) -> Unit) {
    var text by remember { mutableStateOf("") }; val whole = remember { Whole<Card>() }; val state = rememberLazyListState()
    LaunchedEffect(text) {
        val q = text.trim(); if (q.isEmpty()) { whole.start = null; whole.set(listOf()); return@LaunchedEffect }
        delay(250); whole.ask("search", mapOf("q" to q), JSONObject::card); whole.keepLoading(); state.scrollToItem(0)
    }
    OutlinedTextField(text, { text = it }, Modifier.fillMaxWidth(), label = { Text("Search your library") }, singleLine = true)
    if (whole.problem.isNotEmpty()) Dim(whole.problem)
    whole.Follow(state, 0)
    LazyColumn(state = state) { items(whole.count) { i -> val c = whole[i]; if (c == null) Dim("Loading…", Modifier.padding(10.dp).height(44.dp)) else Column(Modifier.fillMaxWidth().focusRing().clickable(onClickLabel = "Add") { pick(c) }.padding(10.dp)) { Text(c.title, maxLines = 1, overflow = TextOverflow.Ellipsis); Dim(listOf(c.type.replaceFirstChar { it.uppercase() }, c.show, if (c.year > 0) "${c.year}" else "").filter { it.isNotEmpty() }.joinToString(" · "), lines = 1) } } }
}

@Composable
fun NewList(kind: String, close: () -> Unit) {
    var name by remember { mutableStateOf("") }; var plex by remember { mutableStateOf(true) }; val picked = remember { mutableStateListOf<Card>() }; var busy by remember { mutableStateOf(false) }
    var inBT by remember { mutableStateOf(false) }; val canBT = kind == "collection" && Api.me?.optBoolean("owner") == true && Api.me?.optBoolean("backtrackarr") == true
    Sheet(if (kind == "collection") "New collection" else "New playlist", close, "Save" to { busy = true; Api.scope; Api.run({ Api.changes++; close() }) { try { Api.post("lists/new", "name" to name, "kind" to kind, "keys" to JSONArray(picked.map { it.key }), "plex" to (plex && !inBT), "where" to if (inBT) "backtrackarr" else "") } finally { busy = false } } }, name.isNotBlank() && !busy) {
        OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), label = { Text("Name") }, singleLine = true); if (!inBT) PlexChoice(plex) { plex = it }
        if (canBT) Row(verticalAlignment = Alignment.CenterVertically) { Switch(inBT, { inBT = it }, Modifier.focusRing().named("Keep it in BackTrackarr (movies and shows)")); Spacer(Modifier.width(8.dp)); Text("Keep it in BackTrackarr (movies and shows)") }
        Dim(if (kind == "collection") "A collection on Plex holds one kind of title from one library." else "A show or album adds all its episodes or tracks.")
        picked.toList().forEachIndexed { i, c -> Row(verticalAlignment = Alignment.CenterVertically) { Text(c.title, Modifier.weight(1f)); TextButton({ picked.removeAt(i) }, Modifier.focusRing()) { Text("Remove") } } }
        Finder { picked += it }
    }
}

@Composable
fun AddToList(c: Card, close: () -> Unit) = AddToList("Add “${c.title}” to a list", listOf(Chosen(c.key, c.type)), close)
@Composable
fun AddToList(titles: List<Chosen>, close: () -> Unit) = AddToList(if (titles.size == 1) "Add 1 title to a list" else "Add ${titles.size} titles to a list", titles, close)
/** Puts one title, or all the ticked ones, into a list, each only if it isn't there yet. */
@Composable
private fun AddToList(heading: String, titles: List<Chosen>, close: () -> Unit) = Sheet(heading, close) {
    var name by remember { mutableStateOf("") }; var kind by remember { mutableStateOf("fixed") }; var plex by remember { mutableStateOf(true) }; var find by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    fun go(f: suspend () -> String) { if (!busy) { busy = true; Api.run { try { val said = f(); Api.changes++; Api.notice = said; close() } finally { busy = false } } } }
    val turns = titles.map { it.key }.chunked(Choosing.AT_ONCE); val n = titles.size
    suspend fun put(id: String, keys: List<String>) = Api.post("list/$id/edit", obj("op" to "add", "keys" to JSONArray(keys), "once" to true))
    // Each part of the titles, only those that aren't in the list yet: trying again after a failure adds none twice.
    suspend fun addTo(id: String, list: String): String {
        var added: Int? = 0; var already = 0
        turns.forEach { val r = put(id, it); added = if (r.has("added")) added?.plus(r.optInt("added")) else null; already += r.optInt("already") } // with no server the count isn't known
        return addedSaid(added, already, n, list)
    }
    suspend fun make(): String {
        val called = name.trim(); val id = Api.post("lists/new", obj("name" to called, "kind" to kind, "keys" to JSONArray(turns.firstOrNull() ?: listOf<String>()), "plex" to plex)).s("id")
        var done = turns.firstOrNull()?.size ?: 0; var why = ""
        if (id.isNotEmpty()) for (part in turns.drop(1)) try { put(id, part); done += part.size } catch (e: java.io.IOException) { why = " " + e.message; break }
        return if (n == 1) "Added to $called." else "$called was made with $done titles.$why"
    }
    Loading("add", { Api.getAll("lists").objects().filter { !it.isSmart() && (it.s("kind") != "watchlist" || it.inBT()) }.sortedBy { it.s("kind") == "collection" } }) { all ->
        LazyColumn {
            item {
                OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), label = { Text("Name of a new list") }, singleLine = true)
                Row(Modifier.horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) { Choice("", listOf("fixed" to "Playlist", "collection" to "Collection"), kind, show = true) { kind = it }; PlexChoice(plex) { plex = it } }
                Button({ go { make() } }, Modifier.focusRing(), enabled = name.isNotBlank() && !busy) { Text("Make it and add") }
                Head("Your lists", Modifier.padding(top = 16.dp)); OutlinedTextField(find, { find = it }, Modifier.fillMaxWidth(), label = { Text("Find a list") }, singleLine = true)
            }
            items(all.filter { it.s("name").contains(find, true) }, key = { it.s("id") }) { l -> Column(Modifier.fillMaxWidth().focusRing().clickable(enabled = !busy) { go { addTo(l.s("id"), l.s("name")) } }.padding(10.dp)) { Text(l.s("name")); Dim((if (l.s("kind") == "collection") "Collection" else if (l.s("kind") == "watchlist") "Watchlist" else "Playlist") + if (l.s("source") == "own") "" else if (l.inBT()) " · BackTrackarr" else " · Plex") } }
        }
    }
}

// ---- filters and smart lists ----

/** [second]: also the second sort ("Then by"). A page with little room leaves it out until one is chosen or asked for. */
@Composable
fun SortChoices(s: JSONObject, second: Boolean = true, set: (JSONObject) -> Unit) {
    val sorts = remember { (Api.menu.optJSONArray("sorts") ?: JSONArray()).let { a -> (0 until a.length()).map { a.getJSONArray(it).let { x -> x.getString(0) to x.getString(1) } } } }
    val way = listOf("" to "lowest first", "1" to "highest first")
    Choice("Sort", sorts, s.s("sort"), show = true) { set(s.copy().put("sort", it)) }
    Choice("", way, if (s.optBoolean("desc")) "1" else "", show = true) { set(s.copy().put("desc", it.isNotEmpty())) }
    if (!second && s.s("then").isEmpty()) return
    Choice("Then by", listOf("" to "nothing") + sorts, s.s("then"), show = true) { set(s.copy().put("then", it)) }
    if (s.s("then").isNotEmpty()) Choice("", way, if (s.optBoolean("thenDesc")) "1" else "", show = true) { set(s.copy().put("thenDesc", it.isNotEmpty())) }
}

private fun kindOf(f: String) = Api.menu.optJSONObject("fields")?.s(f) ?: "text"
private fun nameOf(f: String) = Api.menu.optJSONObject("names")?.s(f)?.ifEmpty { f } ?: f
private fun JSONObject.put2(k: String, i: Int, r: JSONObject?) = copy().also { o -> val l = o.list(k).toMutableList(); if (r == null) l.removeAt(i) else if (i == l.size) l.add(r) else l[i] = r; o.put(k, JSONArray(l)) }

/** The filters beside (or on a phone, above) a library: the usual ones are one
 *  pick each, and anything else is a rule below them. */
@Composable
fun FilterPanel(s: JSONObject, lib: JSONObject, set: (JSONObject) -> Unit) {
    val type = lib.s("type")
    val usual = if (type == "artist") listOf("genre", "decade") else listOf("watched", "inProgress", "genre", "decade", "contentRating") + if (type == "movie") listOf("resolution", "audioLanguage", "watchlist") else listOf("network", "seasons")
    var values by remember { mutableStateOf(mapOf<String, List<String>>()) }; var saving by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { usual.filter { it != "decade" && kindOf(it) != "yesno" }.forEach { f -> runCatching { values = values + (f to Api.getAll("smart/values", "field" to f, "section" to lib.s("id")).strings()) } } }
    val rules = s.list("rules"); fun at(f: String) = rules.indexOfFirst { it.s("field") == f && it.s("op") == "is" && it.s("scope").isEmpty() && it.s("value").isNotEmpty() }
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        usual.forEach { f ->
            val i = at(f); val now = if (i < 0) "" else rules[i].s("value")
            val o = when { kindOf(f) == "yesno" -> listOf("yes" to "Yes", "no" to "No"); f == "decade" -> (2020 downTo 1900 step 10).map { "$it" to "${it}s" }; else -> (values[f] ?: listOf()).map { it to if (f == "resolution" && it.all(Char::isDigit)) it + "p" else if (f == "seasons") count(it.toIntOrNull() ?: 0, "season") else it } }
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text(nameOf(f), Modifier.weight(1f)); Choice("", listOf("" to "Any") + (if (now.isNotEmpty() && o.none { it.first == now }) listOf(now to now) else listOf()) + o, now, modifier = Modifier.widthIn(max = 170.dp), show = true) { v -> set(if (v.isEmpty()) (if (i < 0) s else s.put2("rules", i, null)) else s.put2("rules", if (i < 0) rules.size else i, obj("field" to f, "op" to "is", "value" to v))) } }
        }
        Head("More filters", Modifier.padding(top = 10.dp))
        if (rules.size > 1) Choice("Match", listOf("all" to "all filters", "any" to "any filter"), s.s("match"), show = true) { set(s.copy().put("match", it)) }
        val hide = usual.map(::at).toSet()
        RulesEditor(s, hide, 0, set)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { TextButton({ set(s.copy().put("rules", JSONArray())) }, Modifier.focusRing(), enabled = rules.isNotEmpty()) { Text("Clear filters") }; TextButton({ saving = true }, Modifier.focusRing()) { Text("Save as a smart playlist") } }
    }
    if (saving) SmartEditor(s.copy().put("match", "all").put("rules", JSONArray(listOf(obj("field" to "library", "op" to "is", "value" to lib.s("title"))) + rules.filter(::ready).let { if (it.isEmpty()) listOf() else listOf(obj("match" to s.s("match"), "rules" to JSONArray(it))) })), "smart") { saving = false }
}

@Composable
fun RulesEditor(g: JSONObject, hide: Set<Int>, depth: Int, set: (JSONObject) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        g.list("rules").forEachIndexed { i, r ->
            if (i in hide) return@forEachIndexed
            val gone: @Composable () -> Unit = { TextButton({ set(g.put2("rules", i, null)) }, Modifier.focusRing()) { Text("Remove") } }
            if (r.has("rules") && !r.isNull("rules")) Column(Modifier.border(1.dp, MaterialTheme.colorScheme.outlineVariant, MaterialTheme.shapes.medium).padding(8.dp)) { Row { Choice("", listOf("all" to "All of these", "any" to "Any of these"), r.s("match"), show = true) { set(g.put2("rules", i, r.copy().put("match", it))) }; gone() }; RulesEditor(r, setOf(), depth + 1) { set(g.put2("rules", i, it)) } }
            else {
                // In a films-and-TV list, a top rule can be for one kind only.
                val end: @Composable () -> Unit = {
                    if (depth == 0 && g.s("type") == "mixed") Choice("For", listOf("" to "For every kind", "movie" to "For films only", "show" to "For series only", "season" to "For seasons only", "episode" to "For episodes only"), r.s("kind"), show = true) { k -> set(g.put2("rules", i, r.copy().apply { if (k.isEmpty()) remove("kind") else put("kind", k) })) }
                    gone()
                }
                RuleRow(r, end) { set(g.put2("rules", i, it)) }
            }
        }
        val new = { obj("field" to "genre", "op" to "is", "value" to "") }; val n = g.list("rules").size
        Row { TextButton({ set(g.put2("rules", n, if (depth == 0 && hide.isNotEmpty()) new() else new())) }, Modifier.focusRing()) { Text("Add a rule") }; if (depth < 3) TextButton({ set(g.put2("rules", n, obj("match" to "any", "rules" to JSONArray(listOf(new(), new()))))) }, Modifier.focusRing()) { Text("Add a group") } }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RuleRow(r: JSONObject, gone: @Composable () -> Unit, set: (JSONObject) -> Unit) {
    val f = r.s("field"); val kind = kindOf(f); var all by remember(f) { mutableStateOf(listOf<String>()) }; var text by remember(f, r.s("op")) { mutableStateOf(r.s("value")) }
    val listed = kind == "tag" || kind == "choice" || kind == "collection"
    LaunchedEffect(f) { if (listed) runCatching { all = Api.getAll("smart/values", "field" to f).strings() } }
    val ops = (Api.menu.optJSONObject("ops") ?: JSONObject())
    val fields = remember { Api.menu.list("groups").flatMap { g -> g.strings("fields").map { it to g.s("name") + ": " + nameOf(it) } } }
    Column {
        FlowRow(itemVerticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Choice("", fields.map { if (it.first == f) f to (if (r.s("scope") == "show") "Show’s " else if (r.s("scope") == "episode") "An episode’s " else "") + nameOf(f) else it }, f, show = true) { n -> val k = kindOf(n); set(r.copy().put("field", n).put("op", ops.strings(k).firstOrNull() ?: "is").put("value", if (k == "yesno") "yes" else "")) }
            if (kind != "yesno") Choice("", ops.strings(kind).map { it to it }, r.s("op"), show = true) { set(r.copy().put("op", it).apply { if (kind == "date") put("value", "") }) }
            else Choice("", listOf("yes" to "Yes", "no" to "No"), r.s("value"), show = true) { set(r.copy().put("value", it)) }
            gone()
        }
        if (kind != "yesno") Row(verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(text, { text = it; set(r.copy().put("value", it)) }, Modifier.weight(1f), label = { Text(if (kind == "date") (if (r.s("op").endsWith("in the last")) "Such as 30 days" else "Such as 2026-01-31") else if (kind == "number") "Number" else "Value") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = if (kind == "number") KeyboardType.Decimal else KeyboardType.Text))
            if (all.isNotEmpty()) Choice("Choose", all.filter { text.isEmpty() || it.contains(text, true) || text in all }.take(200).map { it to it }, text) { text = it; set(r.copy().put("value", it)) }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SmartEditor(start: JSONObject, kind0: String, list: JSONObject? = null, close: () -> Unit) {
    var s by remember { mutableStateOf(start) }; var kind by remember { mutableStateOf(kind0) }; var name by remember { mutableStateOf(list?.s("name") ?: "") }; var plex by remember { mutableStateOf(list == null) }; var busy by remember { mutableStateOf(false) }
    var found by remember { mutableStateOf<JSONObject?>(null) }; var problem by remember { mutableStateOf<String?>(null) }
    val fine = s.list("rules").all(::ready)
    LaunchedEffect(s.toString()) { found = null; problem = null; if (fine) { delay(350); try { found = Api.post("smart/preview", s) } catch (e: java.io.IOException) { problem = e.message } } }
    Sheet(if (list != null) "Edit ${list.s("name")}" else if (kind == "collection") "New smart collection" else "New smart playlist", close, "Save" to { busy = true; Api.run({ Api.changes++; close() }) { try { Api.post("lists", "id" to (list?.optInt("id") ?: 0), "name" to name, "kind" to kind, "plex" to plex, "rules" to s) } finally { busy = false } } }, fine && name.isNotBlank() && !busy) {
        Column(Modifier.verticalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
            val starters = Api.menu.optJSONArray("starters")?.objects() ?: listOf()
            if (list == null && starters.isNotEmpty()) { Dim("Start from:"); FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) { starters.forEach { x -> OutlinedButton({ s = x.optJSONObject("rules")!!.copy(); name = x.s("name") }, Modifier.focusRing()) { Text(x.s("name")) } } } }
            OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), label = { Text("Name") }, singleLine = true)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (list == null) Choice("Kind", listOf("smart" to "Smart playlist", "collection" to "Smart collection"), kind, show = true) { kind = it }
                PlexChoice(plex, list != null && list.s("source") != "own") { plex = it }
                val k = if (s.s("type") == "mixed") (if ((s.optJSONArray("kinds")?.length() ?: 0) == 4) "all" else "mixed") else s.s("type")
                Choice("Show me", listOf("movie" to "Films", "show" to "TV series", "episode" to "Episodes", "mixed" to "Films and TV", "all" to "Films, series, seasons and episodes", "" to "Films and series (older lists)", "artist" to "Artists", "album" to "Albums", "track" to "Songs"), k, show = true) {
                    s = if (it == "mixed" || it == "all") s.copy().put("type", "mixed").put("kinds", JSONArray(if (it == "all") listOf("movie", "show", "season", "episode") else listOf("movie", "show"))) else s.copy().put("type", it).apply { remove("kinds") } }
                Choice("Match", listOf("all" to "all rules", "any" to "any rule"), s.s("match"), show = true) { s = s.copy().put("match", it) }
            }
            Dim("A list is saved on Plex only if Plex finds exactly the same titles with your rules.")
            RulesEditor(s, setOf(), 0) { s = it }
            Row(verticalAlignment = Alignment.CenterVertically) { Switch(s.optBoolean("unwatched"), { s = s.copy().put("unwatched", it) }, Modifier.focusRing().named("Only unwatched: a title leaves when watched and comes back to the same place")); Spacer(Modifier.width(8.dp)); Text("Only unwatched: a title leaves when watched and comes back to the same place") }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) { SortChoices(s) { s = it } }
            if (s.s("sort") == "own") Choice("New titles go", listOf("" to "New titles go at the end", "start" to "New titles go at the start", "series" to "New titles go next to their series"), s.s("newAt"), show = true) { s = s.copy().put("newAt", it) }
            OutlinedTextField(if (s.optInt("limit") > 0) s.s("limit") else "", { s = s.copy().put("limit", it.toIntOrNull() ?: 0) }, label = { Text("Most titles (empty for all)") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
            Head(problem ?: found?.let { count(it.optInt("total"), "title") + " right now" } ?: "Fill in every rule to see what matches.")
            found?.cards("cards")?.take(8)?.forEach { Dim(it.spoken) }
        }
    }
}
