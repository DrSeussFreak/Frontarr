package com.drseussfreak.frontarr

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

// The connected apps in full, the same as on the web: on a title's page what
// each copy (Radarr, "Radarr 4K") has of it, with monitor, search, choosing a
// release, quality, remove and subtitles; and the queue, calendar, missing
// and history of one copy or of all together. The server does the work.

private class Ask(val app: String, val title: String, vararg val q: Pair<String, String>)
private fun line(vararg p: String) = p.filter { it.isNotEmpty() }.joinToString(" · ")
private fun lang(m: JSONObject) = m.s("name") + (if (m.optBoolean("hi")) " (for the deaf)" else "") + if (m.optBoolean("forced")) " (forced)" else ""
private fun whenText(s: String, time: Boolean): String {
    val z = runCatching { Instant.parse(s).atZone(ZoneId.systemDefault()) }.getOrNull() ?: runCatching { LocalDate.parse(s).atStartOfDay(ZoneId.systemDefault()) }.getOrNull() ?: return ""
    return if (time) z.format(DateTimeFormatter.ofLocalizedDateTime(FormatStyle.MEDIUM, FormatStyle.SHORT)) else dayText(z.toLocalDate())
}
/** A day in the calendar and Missing lists: "Fri, Mar 6" this year, and with its year when it is another one: "Thu, Mar 6, 2025". */
internal fun dayText(d: LocalDate, today: LocalDate = LocalDate.now(), locale: java.util.Locale = java.util.Locale.getDefault()): String =
    d.format(DateTimeFormatter.ofPattern(if (d.year == today.year) "EEE, MMM d" else "EEE, MMM d, yyyy", locale))

@Composable private fun Act(text: String, main: Boolean = false, on: Boolean = true, act: () -> Unit) =
    if (main) Button(act, Modifier.focusRing(), enabled = on) { Text(text) } else OutlinedButton(act, Modifier.focusRing(), enabled = on) { Text(text) }
@Composable private fun Tick(text: String, on: Boolean, set: (Boolean) -> Unit) =
    Row(Modifier.focusRing().clickable { set(!on) }, verticalAlignment = Alignment.CenterVertically) { Checkbox(on, null, Modifier.padding(8.dp)); Text(text) }

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ArrTitleBox(key: String) {
    var info by remember(key) { mutableStateOf<JSONObject?>(null) }; var beat by remember { mutableIntStateOf(0) }; var busy by remember { mutableStateOf(false) }
    var ask by remember { mutableStateOf<Ask?>(null) }; var removing by remember { mutableStateOf<JSONObject?>(null) }; var subs by remember { mutableStateOf<JSONObject?>(null) }
    LaunchedEffect(key, beat) { runCatching { Api.get("arr/title/$key") }.onSuccess { info = it } }
    val i = info ?: return; val apps = i.list("apps"); if (apps.isEmpty()) return
    val name = line(i.s("show"), i.s("title"))
    fun act(path: String, said: String, vararg b: Pair<String, Any?>) { busy = true; Api.run { try { Api.post(path, *b); if (said.isNotEmpty()) Api.notice = said } finally { busy = false; beat++ } } }
    Column(Modifier.fillMaxWidth().padding(16.dp, 14.dp), Arrangement.spacedBy(10.dp)) {
        Text("In your apps", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
        apps.forEach { x -> OutlinedCard(Modifier.fillMaxWidth()) { Column(Modifier.padding(14.dp), Arrangement.spacedBy(8.dp)) {
            val app = x.s("title"); val id = x.optInt("id"); val base = arrayOf<Pair<String, Any?>>("app" to x.s("name"), "id" to id)
            Head(app)
            if (x.s("error").isNotEmpty()) Text(x.s("error"), color = MaterialTheme.colorScheme.error)
            else if (!x.optBoolean("have")) {
                Dim("Not in $app." + if (x.optBoolean("default") && apps.size > 1) " New titles here go to it." else "")
                if (i.s("ref").isEmpty()) Dim("Plex doesn’t say which title this is. Add it from Add titles on the web page.") else {
                    var prof by remember(x.s("name")) { mutableStateOf(x.list("profiles").firstOrNull()?.s("id") ?: "") }; var dir by remember(x.s("name")) { mutableStateOf(x.list("folders").firstOrNull()?.s("id") ?: "") }; var now by remember { mutableStateOf(true) }
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Choice("Quality", x.list("profiles").map { it.s("id") to it.s("name") }, prof, show = true) { prof = it }
                        Choice("Folder", x.list("folders").map { it.s("id") to it.s("name") }, dir, show = true) { dir = it }
                        Tick("Start searching for it", now) { now = it }
                        Act("Add to $app", on = !busy && prof.isNotEmpty() && dir.isNotEmpty()) { act("arr/add", "Added to $app.", "app" to x.s("name"), "q" to i.s("term"), "ref" to i.s("ref"), "profile" to prof.toInt(), "folder" to dir.toInt(), "search" to now) }
                    }
                }
            } else {
                val kind = x.s("kind"); val mon = x.optBoolean("monitored"); val whole = mapOf("sonarr" to "the show", "radarr" to "the film", "lidarr" to "the artist", "readarr" to "the author")[kind] ?: "it"
                Dim(line(if (mon) "Monitored" else "Not monitored", *x.strings("facts").toTypedArray()))
                x.optJSONObject("part")?.let { p ->
                    val what = p.s("what"); val pid = p.optInt("id"); val pm = p.optBoolean("monitored")
                    val arg: Pair<String, Any?> = when (what) { "episode" -> "episodes" to JSONArray(listOf(pid)); "album" -> "album" to pid; else -> "season" to p.optInt("season") }
                    val q = when (what) { "episode" -> "episode" to "$pid"; "album" -> "album" to "$pid"; else -> "season" to p.s("season") }
                    Dim(line("This $what: " + if (pm) "monitored" else "not monitored", p.s("note")))
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Act("Search for this $what", true, !busy) { act("arr/do", "$app is searching.", *base, "do" to "search", arg) }
                        Act(if (pm) "Stop monitoring this $what" else "Monitor this $what", on = !busy) { act("arr/do", "", *base, "do" to "monitor", "on" to !pm, arg) }
                        Act("Choose a release") { ask = Ask(x.s("name"), name, "id" to "$id", q) }
                    }
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Act(if (mon) "Stop monitoring $whole" else "Monitor $whole", on = !busy) { act("arr/do", "", *base, "do" to "monitor", "on" to !mon) }
                    Act("Search for $whole", on = !busy) { act("arr/do", "$app is searching.", *base, "do" to "search") }
                    if (kind == "radarr") Act("Choose a release") { ask = Ask(x.s("name"), name, "id" to "$id") }
                    Choice("Quality", x.list("profiles").map { it.s("id") to it.s("name") }, x.s("profile"), show = true) { v -> act("arr/do", "Quality changed in $app.", *base, "do" to "profile", "profile" to v.toInt()) }
                    Act("Remove…") { removing = x }
                }
                if (i.s("type") == "show") x.list("seasons").forEach { s ->
                    val n = s.optInt("season"); val label = if (n == 0) "Specials" else "Season $n"; val sm = s.optBoolean("monitored")
                    HorizontalDivider(); Text(label, fontWeight = FontWeight.Medium); Dim(line(if (sm) "Monitored" else "Not monitored", "${s.optInt("have")} of " + count(s.optInt("total"), "episode")))
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Act(if (sm) "Stop monitoring" else "Monitor", on = !busy) { act("arr/do", "", *base, "do" to "monitor", "season" to n, "on" to !sm) }
                        Act("Search", on = !busy) { act("arr/do", "$app is searching.", *base, "do" to "search", "season" to n) }
                        Act("Choose a release") { ask = Ask(x.s("name"), "$name, $label", "id" to "$id", "season" to "$n") }
                    }
                }
            }
        } } }
        i.list("subs").forEach { x -> OutlinedCard(Modifier.fillMaxWidth()) { Column(Modifier.padding(14.dp), Arrangement.spacedBy(8.dp)) {
            val base = arrayOf<Pair<String, Any?>>("app" to x.s("app"), "kind" to x.s("kind"), "id" to x.optInt("id"), "series" to x.optInt("series"))
            Head("Subtitles (${x.s("title")})")
            if (x.s("kind") == "series") { val n = x.optInt("count"); Dim(if (n > 0) "$n episodes missing subtitles" else "No subtitles missing"); if (n > 0) Act("Search for all missing", on = !busy) { act("arr/subs", "${x.s("title")} is searching for the missing subtitles.", *base) } }
            else {
                val miss = x.list("missing"); val have = x.strings("have")
                Dim(line(if (have.isEmpty()) "Has none yet" else "Has " + have.joinToString(), if (miss.isEmpty()) "None missing" else "Missing " + miss.joinToString { lang(it) }))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    miss.forEach { m -> Act("Search and download ${lang(m)}", on = !busy) { act("arr/subs", "Searched. If one was found it is there now.", *base, "lang" to m.s("code"), "hi" to m.optBoolean("hi"), "forced" to m.optBoolean("forced")) } }
                    Act("Choose by hand") { subs = x }
                }
            }
        } } }
    }
    ask?.let { Releases(it) { ask = null } }
    subs?.let { x -> Sheet("Subtitles for $name", { subs = null; beat++ }) { Loading(x.s("id"), { Api.get("arr/subs/find", "app" to x.s("app"), "kind" to x.s("kind"), "id" to x.s("id")) }) { d ->
        val l = d.list("found"); if (l.isEmpty()) Empty("The providers have nothing for it.") else LazyColumn { items(l) { f -> Line(f.s("release").ifEmpty { f.s("provider") }, line(f.s("lang"), if (f.optBoolean("hi")) "for the deaf" else "", if (f.optBoolean("forced")) "forced" else "", f.s("provider"), "match ${f.s("score")}"), "", "Get this one", "Downloaded") {
            Api.post("arr/subs/get", "app" to x.s("app"), "kind" to x.s("kind"), "id" to x.optInt("id"), "series" to x.optInt("series"), "provider" to f.s("provider"), "subtitle" to f.s("subtitle"), "format" to f.s("format"), "hi" to f.optBoolean("hi"), "forced" to f.optBoolean("forced")) } } }
    } } }
    removing?.let { x -> var files by remember { mutableStateOf(false) }
        AlertDialog({ removing = null }, title = { Text("Remove from ${x.s("title")}?") }, text = { Column { Text("${x.s("title")} stops looking for it."); Tick("Delete the files too. They are gone from the disk and from Plex, and this can’t be undone.", files) { files = it } } },
            confirmButton = { TextButton({ removing = null; act("arr/do", "Removed from ${x.s("title")}.", "app" to x.s("name"), "id" to x.optInt("id"), "do" to "delete", "files" to files) }) { Text("Remove") } }, dismissButton = { TextButton({ removing = null }) { Text("Cancel") } }) }
}

@Composable
private fun Line(title: String, about: String, bad: String, button: String, done: String, act: suspend () -> Unit) {
    var sent by remember(title) { mutableStateOf(false) }; var busy by remember(title) { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) { Text(title); Dim(about); if (bad.isNotEmpty()) Text(bad, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
        OutlinedButton({ busy = true; Api.run({ sent = true }) { try { act() } finally { busy = false } } }, Modifier.focusRing(), enabled = !sent && !busy) { Text(if (sent) done else button) }
    }
    HorizontalDivider()
}

@Composable
private fun Releases(a: Ask, close: () -> Unit) = Sheet("Releases for ${a.title}", close) {
    Loading(a.title, { Api.get("arr/releases", "app" to a.app, *a.q) }) { d ->
        val l = d.list("releases")
        if (l.isEmpty()) Empty("The indexers have nothing for this right now.") else LazyColumn { items(l) { r -> val no = r.optBoolean("rejected")
            Line(r.s("title"), line(r.s("quality"), r.s("size"), r.s("indexer"), count(r.optInt("age"), "day") + " old", if (r.s("protocol") == "torrent") count(r.optInt("seeders"), "seeder") else ""), if (no) r.strings("why").joinToString(" · ") else "", if (no) "Get it anyway" else "Get this one", "Sent") { Api.post("arr/grab", "app" to a.app, "guid" to r.s("guid"), "indexerId" to r.optInt("indexerId")) } } }
    }
}

private val shows = listOf("queue" to "Queue", "calendar" to "Calendar", "missing" to "Missing", "history" to "History")

/** Queue, calendar, missing and history, of one copy or of all together. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ArrListsPage() {
    var what by rememberSaveable { mutableStateOf("queue") }; var app by rememberSaveable { mutableStateOf("") }; var beat by remember { mutableIntStateOf(0) }
    var ask by remember { mutableStateOf<Ask?>(null) }; var removing by remember { mutableStateOf<JSONObject?>(null) }; val nav = LocalNav.current
    LaunchedEffect(what) { while (what == "queue") { delay(20_000); if (removing == null) beat++ } }
    Column(Modifier.fillMaxSize().padding(horizontal = 16.dp)) {
        Row(Modifier.horizontalScroll(rememberScrollState()).padding(top = 12.dp), Arrangement.spacedBy(8.dp)) { shows.forEach { (k, t) -> Act(t, k == what) { what = k } } }
        // Another tab or app starts empty, never with the last one's titles.
        key(what, app) { Loading("$what/$app/$beat", { Api.get("arr/list/$what", "app" to app, "page" to "1") }) { d ->
            // Missing and history come in pages of 50; the next ones load as the end comes near, again until they come.
            val apps = d.list("apps"); val paged = what == "missing" || what == "history"
            var rows by remember(d) { mutableStateOf(d.list("items")) }; var ended by remember(d) { mutableStateOf(!paged || rows.size < 50) }; val state = rememberLazyListState()
            val close by remember(d) { derivedStateOf { !ended && (state.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0) >= rows.size - 15 } }
            LaunchedEffect(d, close, rows.size) {
                var i = 0
                while (close && !ended) try { val l = Api.get("arr/list/$what", "app" to app, "page" to "${1 + (rows.size + 49) / 50}").list("items"); ended = l.size < 50; rows = rows + l; break } catch (e: java.io.IOException) { delay(Whole.waits[minOf(i++, 5)]) }
            }
            LazyColumn(state = state, contentPadding = PaddingValues(vertical = 12.dp)) {
                if (apps.size > 1) item { Choice("Which app", listOf("" to "All together") + apps.map { it.s("name") to it.s("title") }, app, show = true) { app = it } }
                items(d.strings("problems")) { Text(it, color = MaterialTheme.colorScheme.error) }
                if (rows.isEmpty()) item { Text(mapOf("queue" to "Nothing is downloading.", "calendar" to "Nothing is due in the next 30 days.", "missing" to "Nothing monitored is missing.")[what] ?: "Nothing has happened yet.", Modifier.padding(vertical = 20.dp)) }
                items(rows) { r ->
                    val tag = if (app.isEmpty() && apps.size > 1) r.s("appTitle") else ""; val key = r.s("key")
                    Column(Modifier.fillMaxWidth().padding(vertical = 8.dp), Arrangement.spacedBy(3.dp)) {
                        Text(r.s("title"), if (key.isEmpty()) Modifier else Modifier.focusRing().clickable { nav.open(Title(key, r.s("title"))) }, fontWeight = FontWeight.Medium)
                        if (r.s("sub").isNotEmpty()) Dim(r.s("sub"))
                        when (what) {
                            "queue" -> { val done = r.optDouble("done", 0.0).toFloat().coerceIn(0f, 1f); LinearProgressIndicator({ done }, Modifier.fillMaxWidth()); Dim(line("${(done * 100).toInt()}%", r.s("status"), if (r.s("left").isEmpty()) "" else r.s("left") + " left", r.s("size"), r.s("client"), tag)); r.strings("why").forEach { Text(it, color = MaterialTheme.colorScheme.error) }; Act("Remove…") { removing = r } }
                            "history" -> { Dim(line(whenText(r.s("when"), true), r.s("said"), r.s("quality"), tag)); if (r.s("release").isNotEmpty()) Dim(r.s("release")) }
                            else -> Dim(line(whenText(r.s("when"), false), if (r.optBoolean("have")) "On disk" else "", tag))
                        }
                        if (what == "missing") FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            val ep = r.optInt("episode"); val al = r.optInt("album"); val id = r.optInt("series")
                            Act("Search") { Api.run { Api.post("arr/do", *listOfNotNull("app" to r.s("app"), "do" to "search", "id" to id, if (ep > 0) "episodes" to JSONArray(listOf(ep)) else null, if (al > 0) "album" to al else null).toTypedArray()); Api.notice = "${r.s("appTitle")} is searching." } }
                            if (!r.s("app").startsWith("readarr")) Act("Choose a release") { ask = Ask(r.s("app"), line(r.s("title"), r.s("sub")), *listOfNotNull("id" to "$id", if (ep > 0) "episode" to "$ep" else null, if (al > 0) "album" to "$al" else null).toTypedArray()) }
                        }
                        HorizontalDivider(Modifier.padding(top = 6.dp))
                    }
                }
                if (paged) item { if (ended) Dim("${d.optInt("total")} in all") else LinearProgressIndicator(Modifier.fillMaxWidth()) }
            }
        } }
    }
    ask?.let { Releases(it) { ask = null } }
    removing?.let { r -> var block by remember { mutableStateOf(false) }
        AlertDialog({ removing = null }, title = { Text("Take this out of the queue?") }, text = { Column { Text(line(r.s("title"), r.s("sub"))); Tick("Never take this release again", block) { block = it } } },
            confirmButton = { TextButton({ removing = null; Api.run({ beat++ }) { Api.post("arr/queue/remove", "app" to r.s("app"), "id" to r.optInt("id"), "blocklist" to block); Api.notice = "Removed from the queue." } }) { Text("Remove") } }, dismissButton = { TextButton({ removing = null }) { Text("Cancel") } }) }
}
