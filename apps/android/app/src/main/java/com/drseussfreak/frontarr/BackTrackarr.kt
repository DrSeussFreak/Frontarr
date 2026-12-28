package com.drseussfreak.frontarr

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject

/** One of BackTrackarr's pages (History, Calendar, Year in review), read-only, drawn
 *  from the blocks BackTrackarr sends. Links to its other pages open here. */
@Composable
fun BTPage(start: String) {
    var path by remember(start) { mutableStateOf(start) }
    val back = remember(start) { mutableStateListOf<String>() }
    val open: (String) -> Unit = { h -> if (btOk(h)) { back += path; path = if (h.startsWith("?")) path.substringBefore('?') + h else h } }
    if (path.substringBefore('?') == "/calendar") { BTCalendar(path) { path = it }; return }
    Loading(path, { Api.get("backtrackarr/page", "path" to path) }) { d ->
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp, 8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (back.isNotEmpty()) TextButton({ path = back.removeAt(back.lastIndex) }, Modifier.focusRing()) { Text("← Back") }
            CompositionLocalProvider(LocalBTHere provides path, LocalBTReplace provides { path = it }) { BTBlocks(d.optJSONArray("Blocks"), open) }
        }
    }
}

private val LocalBTHere = compositionLocalOf { "" }
private val LocalBTReplace = staticCompositionLocalOf<(String) -> Unit> { {} }

private fun btFlat(l: JSONArray?): List<JSONObject> = l.objs().flatMap { x -> if (x.optString("t") == "field" || x.optString("t") == "button") listOf(x) else btFlat(x.optJSONArray("children")) }

/** A form on one of BackTrackarr's pages that only looks things up (History's search,
 *  type and person, its page number). Forms that would change BackTrackarr aren't drawn. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun BTForm(b: JSONObject, open: (String) -> Unit) {
    val here = LocalBTHere.current
    val replace = LocalBTReplace.current
    val to = b.optString("action").ifEmpty { here }.substringBefore('?')
    if (b.optString("method", "get").lowercase() != "get" || !btOk(to)) return
    val fields = remember(b) { btFlat(b.optJSONArray("children")).filter { it.optString("t") == "field" } }
    val vals = remember(b) { mutableStateMapOf<String, String>().apply { for (f in fields) { val n = f.optString("name"); if (f.optString("type") == "checkbox") { if (f.optBoolean("checked")) put(n, f.optString("value", "on")) } else put(n, f.optString("value")) } } }
    val submit = {
        val q = fields.mapNotNull { f -> val n = f.optString("name"); val v = vals[n].orEmpty(); if (n.isEmpty() || v.isEmpty()) null else n + "=" + java.net.URLEncoder.encode(v, "UTF-8").replace("+", "%20") }
        replace(to + if (q.isEmpty()) "" else "?" + q.joinToString("&"))
    }
    @Composable fun items(l: JSONArray?) {
        for (x in l.objs()) {
            val n = x.optString("name")
            when (x.optString("t") to x.optString("type")) {
                "field" to "hidden" -> {}
                "field" to "select" -> {
                    val opts = x.optJSONArray("options").objs().map { it.optString("value") to it.optString("label") }
                    Choice(x.optString("label"), opts, vals[n].orEmpty(), show = true) { vals[n] = it; submit() }
                }
                "field" to "checkbox" -> FilterChip(vals[n] != null, { if (vals[n] != null) vals.remove(n) else vals[n] = x.optString("value", "on"); submit() }, { Text(x.optString("label")) }, Modifier.focusRing())
                else -> when (x.optString("t")) {
                    "field" -> {
                        val number = x.optString("type") == "number"
                        OutlinedTextField(vals[n].orEmpty(), { vals[n] = it }, Modifier.width(if (number) 130.dp else 240.dp).focusRing(), singleLine = true,
                            label = { Text(x.optString("placeholder").ifEmpty { x.optString("label") }) },
                            keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = if (number) androidx.compose.ui.text.input.KeyboardType.Number else androidx.compose.ui.text.input.KeyboardType.Text, imeAction = androidx.compose.ui.text.input.ImeAction.Search),
                            keyboardActions = androidx.compose.foundation.text.KeyboardActions(onSearch = { submit() }))
                    }
                    "button" -> OutlinedButton({ submit() }, Modifier.focusRing()) { Text(x.optString("text").ifEmpty { "Go" }) }
                    "panel", "details", "table", "list" -> BTBlock(x, open)
                    else -> if (x.has("children")) items(x.optJSONArray("children")) else BTBlock(x, open)
                }
            }
        }
    }
    FlowRow(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp), itemVerticalAlignment = androidx.compose.ui.Alignment.CenterVertically) { items(b.optJSONArray("children")) }
}

fun btOk(href: String): Boolean {
    if (href.startsWith("?")) return true // a pager link: only the query, for the page shown
    val p = href.substringBefore('?')
    return p in listOf("/", "/history", "/calendar", "/year", "/show") || p.startsWith("/year/") || p.startsWith("/title/")
}

private fun JSONArray?.objs(): List<JSONObject> = if (this == null) listOf() else (0 until length()).mapNotNull { optJSONObject(it) }

@Composable
private fun BTBlocks(list: JSONArray?, open: (String) -> Unit) {
    for (b in list.objs()) BTBlock(b, open)
}

@Composable
private fun BTBlock(b: JSONObject, open: (String) -> Unit) {
    val kids = b.optJSONArray("children")
    when (b.optString("t")) {
        "h" -> Text(runs(b), style = if (b.optInt("level", 2) <= 2) MaterialTheme.typography.titleLarge else MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 6.dp))
        "p" -> {
            val links = b.optJSONArray("runs").objs().filter { it.optString("href").isNotEmpty() && btOk(it.optString("href")) }
            val all = b.optJSONArray("runs")?.length() ?: 0
            when {
                links.isEmpty() -> Text(runs(b), style = MaterialTheme.typography.bodyMedium)
                links.size > 1 && links.size == all -> Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    links.forEach { l -> OutlinedButton({ open(l.optString("href")) }, Modifier.focusRing()) { Text(l.optString("text")) } }
                }
                else -> Text(runs(b), style = MaterialTheme.typography.bodyMedium, modifier = Modifier.clickable { open(links[0].optString("href")) }.focusRing())
            }
        }
        "panel" -> Card(Modifier.fillMaxWidth()) { Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) { BTBlocks(kids, open) } }
        "cell" -> BTBlocks(kids, open)
        "details" -> {
            var shown by remember { mutableStateOf(b.optBoolean("open")) }
            TextButton({ shown = !shown }, Modifier.focusRing()) { Text((if (shown) "▾ " else "▸ ") + b.optString("text", "More")) }
            if (shown) Column(Modifier.padding(start = 12.dp)) { BTBlocks(kids, open) }
        }
        "table" -> {
            val head = b.optJSONArray("head")?.let { h -> (0 until h.length()).map { h.optString(it) } } ?: listOf()
            if (head.isNotEmpty()) Dim(head.joinToString(" · "))
            val rows = b.optJSONArray("rows")
            for (i in 0 until (rows?.length() ?: 0)) {
                Column(Modifier.fillMaxWidth().padding(vertical = 4.dp)) { rows!!.optJSONArray(i).objs().forEach { c -> BTBlocks(c.optJSONArray("children"), open) } }
                HorizontalDivider()
            }
        }
        "list" -> {
            val items = b.optJSONArray("items")
            for (i in 0 until (items?.length() ?: 0)) Row { Text("• "); Column { BTBlocks(items!!.optJSONArray(i), open) } }
        }
        "link" -> b.optString("href").let { h -> if (btOk(h) && h.isNotEmpty()) OutlinedButton({ open(h) }, Modifier.focusRing()) { Text(b.optString("text").ifEmpty { b.optString("label", "Open") }) } else Text(b.optString("text")) }
        "pre" -> Text(b.optString("text"), fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace)
        "hr" -> HorizontalDivider()
        "form" -> BTForm(b, open)
    }
}

private fun runs(b: JSONObject) = buildAnnotatedString {
    val rs = b.optJSONArray("runs")
    if (rs == null) { append(b.optString("text")); return@buildAnnotatedString }
    for (r in rs.objs()) {
        val style = SpanStyle(fontWeight = if (r.optBoolean("b")) FontWeight.Bold else null, fontStyle = if (r.optBoolean("i")) FontStyle.Italic else null)
        withStyle(style) { append(r.optString("text")) }
    }
}

private val waits = listOf(0 to "Straight away", 5 to "5 minutes", 15 to "15 minutes", 30 to "30 minutes", 60 to "1 hour", 120 to "2 hours", 180 to "3 hours", 360 to "6 hours", 720 to "12 hours", 1440 to "1 day")
private val units = listOf(1 to "minutes", 60 to "hours", 1440 to "days")

/** The rule for one Sonarr or Radarr copy among those BackTrackarr answered with. */
fun autoDeleteRuleOf(info: JSONObject?, instance: String, arrId: Long): JSONObject? =
    info?.optJSONArray("rules").objs().firstOrNull { it.optString("instance") == instance && it.optLong("arr_id") == arrId }

/** Whether what is on screen differs from what BackTrackarr holds: then it isn't saved yet, whatever the switch shows. */
fun autoDeleteUnsaved(held: JSONObject, on: Boolean, users: List<String>, wait: Int, whole: Boolean?, keep: Int?): Boolean =
    on != held.optBoolean("enabled") || users.toSet() != held.optJSONArray("users").strings().toSet() || wait != held.optInt("wait_minutes") ||
        whole != null && whole != held.optBoolean("whole_series") || keep != null && keep != held.optInt("keep_last")

/**
 * What to say after a save: read from what BackTrackarr holds now ([held], read back after saving), not from what was sent.
 * Anything it didn't take is said in plain words. Null [held]: it took the save, but couldn't be read back.
 */
fun autoDeleteSaid(title: String, sent: JSONObject, held: JSONObject?, person: (String) -> String = { it }): String {
    if (held == null) return "Saved for $title, but BackTrackarr couldn’t be read back just now, so what it holds isn’t shown here. Pull down to look again."
    val on = held.optBoolean("enabled"); val whole = held.optBoolean("whole_series")
    val said = if (whole) (if (on) "Auto-delete on for $title, and the whole show goes when it is finished" else "The whole show goes once $title is finished") else if (on) "Auto-delete on for $title" else "Auto-delete off for $title"
    val notes = mutableListOf<String>()
    if (sent.optBoolean("enabled") != on) notes += if (on) "BackTrackarr still has it on." else "BackTrackarr did not turn it on."
    if (sent.has("whole_series") && sent.optBoolean("whole_series") != whole) notes += if (whole) "BackTrackarr still removes the whole show when it is finished." else "BackTrackarr did not take “the whole show”."
    val has = held.optJSONArray("users").strings()
    val dropped = sent.optJSONArray("users").strings().filter { it !in has }
    if (dropped.isNotEmpty()) notes += "BackTrackarr doesn’t know " + dropped.joinToString(", ", transform = person) + ", so " + (if (dropped.size == 1) "that person was" else "they were") + " left out."
    if (sent.optInt("wait_minutes") != held.optInt("wait_minutes")) notes += "BackTrackarr holds another wait than the one sent."
    if (sent.has("keep_last") && sent.optInt("keep_last") != held.optInt("keep_last")) notes += "BackTrackarr keeps ${held.optInt("keep_last")} newest episodes, not the number sent."
    return if (notes.isEmpty()) said else "$said. " + notes.joinToString(" ")
}

/** Auto-delete for one movie or show: set here, carried out by BackTrackarr. What is shown is what BackTrackarr holds: read when the page opens, on every refresh, and again after each save. */
@Composable
fun AutoDeleteBox(key: String, title: String, movie: Boolean) {
    var info by remember(key) { mutableStateOf<JSONObject?>(null) }
    var failed by remember(key) { mutableStateOf<String?>(null) }
    var reads by remember(key) { mutableIntStateOf(0) }; var again by remember { mutableIntStateOf(0) }
    suspend fun read(): JSONObject? = try { Api.get("backtrackarr/autodelete", "key" to key).also { info = it; failed = null; reads++; it.optJSONArray("names")?.let { n -> Api.moreNames = n.objs() } } }
        catch (e: java.io.IOException) { failed = e.message ?: "BackTrackarr didn’t answer."; null }
    LaunchedEffect(key, again, Api.changes) { read() }
    val d = info
    Column(Modifier.fillMaxWidth().padding(16.dp, 14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (d == null) {
            // Not a silence: without this, a rule that couldn't be read looked like a title with no auto-delete.
            failed?.let { f -> Text("Auto-delete", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold); Dim("Auto-delete couldn’t be read from BackTrackarr just now."); Dim(f); OutlinedButton({ again++ }, Modifier.focusRing()) { Text("Try again") } }
            return@Column
        }
        val rules = d.optJSONArray("rules").objs()
        val people = d.optJSONArray("people")?.let { a -> (0 until a.length()).map { a.optString(it) } } ?: listOf()
        Text("Auto-delete", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
        if (rules.isEmpty()) { Dim("BackTrackarr doesn’t find this title in " + (if (movie) "Radarr" else "Sonarr") + ", so auto-delete can’t be set for it here."); return@Column }
        Dim("BackTrackarr deletes the files once everyone ticked has watched, after the wait." + if (d.optBoolean("on", true)) "" else " Auto-delete is switched off in BackTrackarr, so nothing is deleted until it is on.")
        if (failed != null) Dim("BackTrackarr couldn’t be read again just now, so this is as it was a moment ago.")
        for (r in rules) key(r.optString("instance"), r.optLong("arr_id")) { AutoDeleteRule(r, rules.size > 1, people, title, movie, if (d.has("keep_in_playlists")) d.optBoolean("keep_in_playlists") else null, reads, ::read) }
    }
}

@Composable
private fun AutoDeleteRule(r: JSONObject, many: Boolean, people: List<String>, title: String, movie: Boolean, listsKept: Boolean?, reads: Int, read: suspend () -> JSONObject?) {
    var on by remember(r) { mutableStateOf(r.optBoolean("enabled")) }
    val who = remember(r) { mutableStateListOf<String>().apply { r.optJSONArray("users")?.let { a -> for (i in 0 until a.length()) add(a.optString(i)) } } }
    var wait by remember(r) { mutableStateOf(r.optInt("wait_minutes")) }
    // A set choice up to a day, or Custom: any number of minutes, hours or days.
    var custom by remember(r) { mutableStateOf(waits.none { it.first == wait }) }
    var unit by remember(r) { mutableIntStateOf(if (custom) listOf(1440, 60, 1).first { wait > 0 && wait % it == 0 || it == 1 } else 60) }
    var amount by remember(r) { mutableStateOf(if (custom) (wait / unit).toString() else "1") }
    fun setCustom() { wait = (amount.toIntOrNull() ?: -1).let { if (it < 0) -1 else it * unit } }
    var asking by remember { mutableStateOf(false) }
    // Only a show has this, and only a BackTrackarr new enough to know it;
    // left out when saving, BackTrackarr keeps what it has.
    val hasWhole = !movie && r.has("whole_series") && !r.isNull("whole_series")
    var whole by remember(r) { mutableStateOf(r.optBoolean("whole_series")) }
    val hasKeep = !movie && r.has("keep_last") && !r.isNull("keep_last")
    var keep by remember(r) { mutableStateOf(r.optInt("keep_last").toString()) }
    var saves by remember { mutableIntStateOf(0) }; var busy by remember { mutableStateOf(false) }
    val keepN = if (hasKeep) (keep.toIntOrNull() ?: 0).coerceAtMost(500) else null
    val unsaved = saves >= 0 && autoDeleteUnsaved(r, on, who.toList(), wait, if (hasWhole) whole else null, keepN)
    val save = { busy = true; Api.run({ busy = false }) { try {
        val b = obj("instance" to r.optString("instance"), "arr_id" to r.optLong("arr_id"), "enabled" to on, "users" to JSONArray(who.toList()), "wait_minutes" to wait)
        if (hasWhole) b.put("whole_series", whole)
        if (keepN != null) b.put("keep_last", keepN)
        Api.post("backtrackarr/autodelete", b)
        // What BackTrackarr holds now is read back and shown: the switches follow it, not what was tapped.
        val held = autoDeleteRuleOf(read(), r.optString("instance"), r.optLong("arr_id"))
        if (held == null) { r.put("enabled", on).put("users", JSONArray(who.toList())).put("wait_minutes", wait); if (hasWhole) r.put("whole_series", whole); if (keepN != null) r.put("keep_last", keepN); saves++ }
        Api.notice = autoDeleteSaid(title, b, held, Api::person)
    } finally { busy = false } }; Unit }
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            if (many) Text("In " + r.optString("instance").replace('_', ' '), fontWeight = FontWeight.Bold)
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) { Switch(on, { on = it }, Modifier.focusRing().named("Delete after watching")); Spacer(Modifier.width(8.dp)); Text("Delete after watching") }
            if (hasWhole) {
                Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) { Switch(whole, { whole = it }, Modifier.focusRing().named("Delete the whole show when finished")); Spacer(Modifier.width(8.dp)); Text("Delete the whole show when finished") }
                Dim("Takes the show out of Sonarr, with every file, once everyone ticked has watched every episode and the show has ended. Until then no episode is deleted, unless “Delete after watching” is on too.")
            }
            if (people.isEmpty()) Dim("No one to choose yet.") else {
                Dim("Once these have watched:")
                Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    people.forEach { p -> FilterChip(p in who, { if (p in who) who.remove(p) else who.add(p) }, { Text(Api.person(p)) }, Modifier.focusRing()) }
                }
            }
            Dim("Then wait:")
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                waits.forEach { (m, t) -> FilterChip(!custom && m == wait, { custom = false; wait = m }, { Text(t) }, Modifier.focusRing()) }
                FilterChip(custom, { custom = true; setCustom() }, { Text("Custom…") }, Modifier.focusRing())
            }
            if (custom) Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                OutlinedTextField(amount, { amount = it.filter(Char::isDigit).take(6); setCustom() }, Modifier.width(110.dp).focusRing(), singleLine = true, label = { Text("How many") },
                    keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Number))
                units.forEach { (m, t) -> FilterChip(unit == m, { unit = m; setCustom() }, { Text(t) }, Modifier.focusRing()) }
            }
            if (hasKeep) OutlinedTextField(keep, { keep = it.filter(Char::isDigit).take(3) }, Modifier.width(280.dp).focusRing(), singleLine = true, label = { Text("Newest episodes to always keep (0: none)") },
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Number))
            if (listsKept == true) Dim("Anything in a Plex playlist stays too.")
            // A switch moved here is only a wish until Save sends it: said in so many words, so nobody leaves thinking it is set.
            if (unsaved) Text("Not saved yet. Tap Save to send this to BackTrackarr.", color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Medium)
            Button({ when { (on || hasWhole && whole) && who.isEmpty() -> Api.notice = "Tick who has to watch it first."; wait !in 0..525600 -> Api.notice = "Choose a wait from 0 minutes up to a year."; hasWhole && whole && !r.optBoolean("whole_series") || on && !r.optBoolean("enabled") -> asking = true; else -> save() } }, Modifier.focusRing(), enabled = !busy) { Text(if (busy) "Saving…" else "Save") }
            if (r.optBoolean("tagged")) Dim("Also chosen by its tag in " + if (movie) "Radarr." else "Sonarr.")
            if (listsKept != null) WaitingFiles(r.optString("instance"), r.optLong("arr_id"), title, reads + saves) // an older BackTrackarr has no such list
        }
    }
    val names = who.joinToString(", ") { Api.person(it) }
    if (asking && hasWhole && whole) AlertDialog({ asking = false }, { TextButton({ asking = false; save() }, Modifier.focusRing()) { Text("Delete the whole show when finished") } }, dismissButton = { TextButton({ asking = false }) { Text("Cancel") } },
        title = { Text("Delete all of $title when it is finished?") }, text = { Text("BackTrackarr takes it out of Sonarr, with every file, once $names have watched every episode and the show has ended.") })
    else if (asking) AlertDialog({ asking = false }, { TextButton({ asking = false; save() }, Modifier.focusRing()) { Text("Delete after watching") } }, dismissButton = { TextButton({ asking = false }) { Text("Cancel") } },
        title = { Text("Delete $title's files after watching?") }, text = { Text("BackTrackarr deletes them once $names have watched.") })
}

/** One title's files that will be deleted, each with Keep. */
@Composable
private fun WaitingFiles(instance: String, arrId: Long, title: String, saves: Int) {
    var answer by remember(instance, arrId) { mutableStateOf<JSONObject?>(null) }
    var failed by remember(instance, arrId) { mutableStateOf(false) }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(instance, arrId, saves, again) {
        val got = runCatching { Api.get("backtrackarr/autodelete/waiting", "instance" to instance, "arr_id" to arrId.toString()) }.getOrNull()
        failed = got == null
        answer = got
    }
    if (failed) { Dim("What is waiting to be deleted isn’t known right now."); return }
    val files = answer?.optJSONArray("files").objs()
    if (files.isEmpty()) return
    Dim(if (answer?.optBoolean("on", true) == false) "Would be deleted if auto-delete were on in BackTrackarr:" else "Waiting to be deleted:")
    for (f in files) Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        val kept = f.optBoolean("kept"); val due = f.optLong("due") * 1000
        Column(Modifier.weight(1f)) {
            Text(f.optString("item").ifEmpty { title })
            Dim(if (kept) "Kept" else if (due > System.currentTimeMillis()) "after " + java.text.DateFormat.getDateTimeInstance(java.text.DateFormat.MEDIUM, java.text.DateFormat.SHORT).format(java.util.Date(due)) else "at the next check")
        }
        OutlinedButton({ Api.run {
            Api.post("backtrackarr/autodelete/keep", obj("instance" to instance, "arr_id" to arrId, "key" to f.optString("key"), "keep" to !kept))
            Api.notice = if (kept) "It can be deleted again" else "Kept: it won’t be deleted"; again++
        } }, Modifier.focusRing()) { Text(if (kept) "Allow again" else "Keep") }
    }
}

/** BackTrackarr's Calendar: each day with what airs, comes out or releases. */
@Composable
fun BTCalendar(path: String, go: (String) -> Unit) {
    val nav = LocalNav.current
    val mine = path.contains("mine=1")
    fun withMine(u: String, on: Boolean): String {
        if (u.isEmpty()) return u
        val base = u.substringBefore('?'); val q = u.substringAfter('?', "").split('&').filter { it.isNotEmpty() && !it.startsWith("mine=") }.toMutableList()
        if (on) q += "mine=1"
        return base + if (q.isEmpty()) "" else "?" + q.joinToString("&")
    }
    // Your recordings go on the same days, beside what Sonarr and Radarr expect.
    Loading(path, { Api.get("backtrackarr/page", "path" to path, "data" to "1").also { d -> if (Api.me?.optBoolean("live") == true) runCatching { d.put("recordings", Api.get("recordings").optJSONArray("scheduled")) } } }) { d ->
        val days = d.optJSONArray("Days").objs()
        val recs = d.optJSONArray("recordings").objs().groupBy { java.time.Instant.ofEpochSecond(it.optLong("begins")).atZone(java.time.ZoneId.systemDefault()).toLocalDate().toString() }
        val week = if (days.any { it.optBoolean("Today") } && d.optString("Today").isNotEmpty()) d.optString("Today").let { t -> t.substringBefore('?') + "?" + (t.substringAfter('?', "").split('&').filter { it.isNotEmpty() && !it.startsWith("view=") } + "view=week").joinToString("&") } else d.optString("Week")
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 24.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            item {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(d.optString("Label", "Calendar"), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton({ go(withMine(d.optString("Prev"), mine)) }, Modifier.focusRing()) { Text("← Earlier") }
                        OutlinedButton({ go(withMine(d.optString("Today"), mine)) }, Modifier.focusRing()) { Text("Today") }
                        OutlinedButton({ go(withMine(d.optString("Next"), mine)) }, Modifier.focusRing()) { Text("Later →") }
                    }
                    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(d.optString("View") == "month", { go(withMine(d.optString("Month"), mine)) }, { Text("Month") }, Modifier.focusRing())
                        FilterChip(d.optString("View") == "week", { go(withMine(week, mine)) }, { Text("Week") }, Modifier.focusRing())
                        FilterChip(mine, { go(withMine(path, !mine)) }, { Text("★ Only mine") }, Modifier.focusRing())
                    }
                    if (d.optString("Problem").isNotEmpty()) Text(d.optString("Problem"), color = MaterialTheme.colorScheme.error)
                    if (d.optBoolean("NoArr")) Dim("Connect Sonarr or Radarr in BackTrackarr to see what comes out.")
                }
            }
            val shown = days.filter { it.optBoolean("InMonth", true) && (it.optBoolean("Today") || (it.optJSONArray("Items")?.length() ?: 0) > 0 || recs.containsKey(it.optString("Date").take(10))) }
            if (shown.isEmpty()) item { Dim("Nothing on these days.") }
            items(shown.size) { i ->
                val day = shown[i]
                val date = runCatching { java.time.LocalDate.parse(day.optString("Date").take(10)) }.getOrNull()
                Column(Modifier.fillMaxWidth().padding(top = 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text((date?.format(java.time.format.DateTimeFormatter.ofPattern("EEEE d MMMM")) ?: day.optString("Date")) + if (day.optBoolean("Today")) " · today" else "",
                        fontWeight = FontWeight.Bold, color = if (day.optBoolean("Today")) MaterialTheme.colorScheme.primary else androidx.compose.ui.graphics.Color.Unspecified)
                    val its = day.optJSONArray("Items").objs(); val rs = recs[day.optString("Date").take(10)].orEmpty()
                    if (its.isEmpty() && rs.isEmpty()) Dim("Nothing today.")
                    for (a in rs) Surface(Modifier.fillMaxWidth().clickable { nav.top("dvr") }, MaterialTheme.shapes.small, androidx.compose.ui.graphics.Color(0x2ee5484d)) {
                        Column(Modifier.padding(10.dp)) {
                            Text("⏺ " + a.s("show").ifEmpty { a.s("title") }, fontWeight = FontWeight.Bold)
                            Dim(listOf(if (a.optInt("season") > 0) "S${a.optInt("season")} E${a.optInt("episode")}" else "", time(a.optLong("begins")), a.s("channel"), "recording").filter { it.isNotEmpty() }.joinToString(" · "))
                        }
                    }
                    for (x in its) {
                        val at = x.optLong("at")
                        val time = if (at > 0 && (x.optString("kind") == "episode" || x.optString("what") == "airs")) java.time.Instant.ofEpochSecond(at).atZone(java.time.ZoneId.systemDefault()).toLocalTime().format(java.time.format.DateTimeFormatter.ofPattern("h:mm a")) else x.optString("what")
                        val line = listOf(x.optString("detail"), time, if (x.optBoolean("here")) "✓ ready" else "").filter { it.isNotEmpty() }.joinToString(" · ")
                        Card(Modifier.fillMaxWidth().focusRing().clickable {
                            Api.run { val cs = Api.get("search", "q" to x.optString("title")).cards("cards"); val hit = cs.firstOrNull { (it.type == "show" || it.type == "movie") && it.title.equals(x.optString("title"), true) } ?: cs.firstOrNull { it.type == "show" || it.type == "movie" }
                                if (hit != null) nav.open(Title(hit.key, hit.title)) else Api.notice = x.optString("title") + " isn't in Plex yet." }
                        }) {
                            Column(Modifier.padding(12.dp, 8.dp)) {
                                Text((if (x.optBoolean("Mine")) "★ " else "") + x.optString("title"), fontWeight = FontWeight.Bold)
                                if (line.isNotEmpty()) Dim(line)
                            }
                        }
                    }
                }
            }
        }
    }
}
