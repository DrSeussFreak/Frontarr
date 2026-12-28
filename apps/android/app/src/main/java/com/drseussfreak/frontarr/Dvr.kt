package com.drseussfreak.frontarr

import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import org.json.JSONObject
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

// The DVR: choices for recording a series or changing a rule, the DVR page
// (recording now, scheduled, series rules, recorded, failed), other showings
// for a clash, your channels, finding something in the guide, one channel's list.

private val Red = Color(0xffe5484d)

fun airingName(a: JSONObject) = a.s("show").ifEmpty { a.s("title") }
fun airingAbout(a: JSONObject) = listOfNotNull(
    if (a.s("show").isNotEmpty() && a.optInt("season") > 0 && a.optInt("episode") > 0) "S${a.optInt("season")} E${a.optInt("episode")}" else null,
    if (a.s("show").isNotEmpty() && a.s("show") != a.s("title")) a.s("title") else null,
    if (a.optBoolean("new")) "New" else null, if (a.s("kind") == "film") "Film" else null).joinToString(" · ")
fun channelName(a: JSONObject): String { val c = a.s("channel"); val n = a.s("number"); return if (n.isNotEmpty() && c.startsWith("$n ")) c else listOf(n, c).filter { it.isNotEmpty() }.joinToString(" ") }
fun dayTime(t: Long): String {
    fun mid(ms: Long) = Calendar.getInstance().apply { timeInMillis = ms; set(Calendar.HOUR_OF_DAY, 0); set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0); set(Calendar.MILLISECOND, 0) }.timeInMillis
    val days = Math.round((mid(t * 1000) - mid(System.currentTimeMillis())) / 86_400_000.0)
    val day = when (days) { 0L -> "Today"; 1L -> "Tomorrow"; else -> SimpleDateFormat("EEE MMM d", Locale.getDefault()).format(Date(t * 1000)) }
    return day + " " + time(t)
}

fun setChannel(id: String, vararg what: Pair<String, Any?>) = Api.run({ Api.changes++ }) { Api.post("guide/channel", "id" to id, *what) }

@Composable private fun RecTag(series: Boolean) = Text(if (series) "Series" else "Rec", Modifier.padding(end = 4.dp).background(Red, RoundedCornerShape(4.dp)).padding(horizontal = 4.dp), Color.White, style = MaterialTheme.typography.labelSmall)

/** A list to pick one of, shown as a button that opens a menu. */
@Composable
private fun Choose(label: String, options: List<Pair<String, String>>, value: String, set: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Column {
        Dim(label)
        Box {
            OutlinedButton({ open = true }, Modifier.focusRing().fillMaxWidth()) { Text(options.firstOrNull { it.first == value }?.second ?: value, maxLines = 1, overflow = TextOverflow.Ellipsis) }
            DropdownMenu(open, { open = false }) { options.forEach { (k, t) -> DropdownMenuItem({ Text(t) }, { set(k); open = false }) } }
        }
    }
}

/** The choices for recording a series (guid) or for changing a rule (sub). */
@Composable
fun RecordChoices(guid: String?, sub: String?, name: String, close: () -> Unit) {
    val values = remember { mutableStateMapOf<String, String>() }
    var lib by remember { mutableIntStateOf(0) }; var folder by remember { mutableIntStateOf(0) }; var sure by remember { mutableStateOf(false) }
    var opts by remember { mutableStateOf<JSONObject?>(null) }
    LaunchedEffect(guid, sub) { Api.run { opts = if (sub != null) Api.get("dvr/options", "sub" to sub) else Api.get("dvr/options", "guid" to (guid ?: "")) } }
    val o = opts; val c = o?.list("choices")?.firstOrNull { sub != null || it.optBoolean("series") }
    val libs = o?.list("libraries") ?: emptyList()
    LaunchedEffect(c) { if (c != null && lib == 0) { lib = c.optInt("library"); folder = c.optInt("folder"); if (libs.none { it.optInt("id") == lib }) lib = libs.firstOrNull()?.optInt("id") ?: 0 } }
    fun save() {
        if (c == null) return
        val prefs = JSONObject(); c.list("settings").forEach { s -> values[s.s("id")]?.let { if (it != s.s("value")) prefs.put(s.s("id"), it) } }
        Api.run({ Api.changes++; close() }) {
            if (sub != null) { Api.post("dvr/rule", "sub" to sub, "prefs" to prefs, "library" to lib, "folder" to folder); Api.notice = "Changed." }
            else { val r = Api.post("record", "guid" to guid, "series" to true, "prefs" to prefs, "library" to lib, "folder" to folder); Api.notice = r.s("message").ifEmpty { "The series will record." } }
        }
    }
    AlertDialog(close, { if (c != null) Button(::save, Modifier.focusRing()) { Text(if (sub != null) "Save" else "Record the series") } }, dismissButton = { TextButton(close, Modifier.focusRing()) { Text("Cancel") } },
        title = { Text(if (sub != null) "Change “$name”" else "Record the series: $name") }, text = {
            Column(Modifier.verticalScroll(rememberScrollState()), Arrangement.spacedBy(10.dp)) {
                when {
                    o == null -> Dim("Loading…")
                    c == null -> Text("Plex can only record this one showing, not a series.")
                    else -> {
                        if (sub == null) Dim("Every episode that comes on, with these choices. You can change them later on the DVR page.")
                        @Composable fun one(s: JSONObject) {
                            val id = s.s("id"); val v = values[id] ?: s.s("value"); val options = s.optJSONArray("options")
                            when {
                                options != null -> Choose(s.s("label"), (0 until options.length()).map { options.getJSONArray(it).let { p -> p.getString(0) to (if (p.length() > 1) p.getString(1) else p.getString(0)) } }, v) { values[id] = it }
                                s.s("type") == "bool" -> Row(verticalAlignment = Alignment.CenterVertically) { Switch(v == "true", { values[id] = it.toString() }, Modifier.focusRing().named(s.s("label"))); Spacer(Modifier.width(8.dp)); Text(s.s("label")) }
                                s.s("type") == "int" -> Row(verticalAlignment = Alignment.CenterVertically) { Text(s.s("label"), Modifier.weight(1f)); OutlinedButton({ values[id] = maxOf(0, (v.toIntOrNull() ?: 0) - 1).toString() }, Modifier.focusRing()) { Text("−") }; Text(" $v ", fontWeight = FontWeight.Bold); OutlinedButton({ values[id] = minOf(180, (v.toIntOrNull() ?: 0) + 1).toString() }, Modifier.focusRing()) { Text("+") } }
                                else -> OutlinedTextField(v, { values[id] = it }, label = { Text(s.s("label")) })
                            }
                        }
                        c.list("settings").filter { !it.optBoolean("more") }.forEach { one(it) }
                        if (libs.isNotEmpty()) {
                            Choose("Library", libs.map { it.optInt("id").toString() to it.s("title") }, lib.toString()) { lib = it.toInt(); folder = libs.first { l -> l.optInt("id") == lib }.list("folders").firstOrNull()?.optInt("id") ?: 0 }
                            libs.firstOrNull { it.optInt("id") == lib }?.let { l -> Choose("Folder", l.list("folders").map { it.optInt("id").toString() to it.s("path") }, folder.toString()) { folder = it.toInt() } }
                        }
                        val more = c.list("settings").filter { it.optBoolean("more") }
                        if (more.isNotEmpty()) { Head("More choices", Modifier.padding(top = 8.dp)); more.forEach { one(it) } }
                        if (sub != null) OutlinedButton({ sure = true }, Modifier.focusRing()) { Text("Stop recording it", color = Red) }
                    }
                }
            }
        })
    if (sure) AlertDialog({ sure = false }, { TextButton({ sure = false; Api.run({ Api.changes++; close() }) { Api.post("unrecord", "sub" to sub); Api.notice = "“$name” won’t record any more." } }, Modifier.focusRing()) { Text("Stop recording", color = Red) } },
        dismissButton = { TextButton({ sure = false }, Modifier.focusRing()) { Text("Keep it") } }, title = { Text("Stop recording “$name”?") }, text = { Text("What is already recorded stays.") })
}

/** Other showings of a programme, to record one instead of one that clashes. */
@Composable
fun OtherShowings(a: JSONObject, close: () -> Unit) {
    var l by remember { mutableStateOf<List<JSONObject>?>(null) }
    LaunchedEffect(a) { Api.run { l = Api.get("dvr/showings", "guid" to a.s("guid")).list("showings").filter { !(it.optLong("begins") == a.optLong("begins") && it.s("channelId") == a.s("channelId")) } } }
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text("Other showings of " + airingName(a)) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
            val x = l
            when {
                x == null -> Dim("Loading…")
                x.isEmpty() -> Text("The guide has no other showing of it. To keep it, skip another recording at that time, or move this series up in Series rules.")
                else -> x.forEach { s ->
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) { Text(dayTime(s.optLong("begins")), fontWeight = FontWeight.Medium); Dim(listOf(channelName(s), airingAbout(s)).filter { it.isNotEmpty() }.joinToString(" · ")) }
                        if (s.s("sub").isNotEmpty()) Text("Set to record", color = Red) else OutlinedButton({
                            Api.run({ Api.changes++; close() }) { Api.post("record", "guid" to s.s("guid"), "series" to false, "at" to s.optLong("begins"), "channel" to s.s("channelId")); if (a.s("op").isNotEmpty()) Api.post("dvr/skip", "op" to a.s("op")); Api.notice = "It will record then, and the one that clashed won’t." }
                        }, Modifier.focusRing()) { Text("Record this one instead") }
                    }
                }
            }
        }
    })
}

/** Every channel: ★ for a favourite, and whether it shows in the guide. */
@Composable
fun YourChannels(chans: List<JSONObject>, close: () -> Unit) {
    val fav = remember { mutableStateListOf(*chans.filter { it.optBoolean("fav") }.map { it.s("id") }.toTypedArray()) }
    val hidden = remember { mutableStateListOf(*chans.filter { it.optBoolean("hidden") }.map { it.s("id") }.toTypedArray()) }
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Done") } }, title = { Text("Your channels") }, text = {
        LazyColumn(Modifier.heightIn(max = 520.dp)) {
            item { Dim("★ puts a channel at the top. Turn Show off to leave it out of the guide. Only you see these.") }
            items(chans) { c ->
                val id = c.s("id"); val isFav = id in fav; val shown = id !in hidden
                Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                    TextButton({ if (isFav) fav.remove(id) else fav.add(id); setChannel(id, "fav" to !isFav) }, Modifier.focusRing().named((if (isFav) "Not a favourite: " else "Make a favourite: ") + c.s("number") + " " + c.s("name"))) { Text(if (isFav) "★" else "☆", color = if (isFav) Color(0xfff5b301) else MaterialTheme.colorScheme.onSurfaceVariant) }
                    ChannelLogo(c.s("logo"), Modifier.size(40.dp, 28.dp)); Text(c.s("number"), fontWeight = FontWeight.Bold); Text(c.s("name"), Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Switch(shown, { if (it) hidden.remove(id) else hidden.add(id); setChannel(id, "hidden" to !it) }, Modifier.focusRing().named("Show ${c.s("number")} ${c.s("name")}"))
                }
            }
        }
    })
}

/** Shows and films found in the guide, with their coming showings. */
@Composable
fun GuideSearch(q: String, close: () -> Unit) {
    var r by remember { mutableStateOf<JSONObject?>(null) }; var picked by remember { mutableStateOf<JSONObject?>(null) }; var series by remember { mutableStateOf<JSONObject?>(null) }
    LaunchedEffect(q) { Api.run { r = Api.get("guide/search", "q" to q) } }
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text("“$q” in the guide") }, text = {
        val x = r
        LazyColumn(Modifier.heightIn(max = 560.dp)) {
            if (x == null) item { Dim("Looking in the guide…") }
            else if (x.list("results").isEmpty()) item { Text("Nothing in the guide called “$q”.") }
            else x.list("results").forEach { f ->
                item {
                    Row(Modifier.padding(top = 14.dp), verticalAlignment = Alignment.CenterVertically) {
                        Head(f.s("title") + (if (f.optInt("year") > 0) " (${f.optInt("year")})" else ""), Modifier.weight(1f))
                        if (f.s("sub").isNotEmpty()) Text("Series set to record", color = Red, style = MaterialTheme.typography.labelMedium)
                        else if (x.optBoolean("owner") && f.s("type") == "show" && f.list("showings").isNotEmpty()) TextButton({ series = f.list("showings").first() }, Modifier.focusRing()) { Text("Record the series…") }
                    }
                }
                if (f.list("showings").isEmpty()) item { Dim("Not on in the coming days.") }
                items(f.list("showings").take(8)) { a ->
                    Row(Modifier.fillMaxWidth().focusRing().clickable { picked = a }.padding(vertical = 8.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                        Text(dayTime(a.optLong("begins")), Modifier.width(130.dp)); Column(Modifier.weight(1f)) { Text(channelName(a)); Dim(airingAbout(a), lines = 1) }
                        if (a.s("sub").isNotEmpty()) RecTag(a.optBoolean("series"))
                    }
                }
            }
        }
    })
    picked?.let { a -> Programme(obj("id" to a.s("channelId"), "dvr" to "", "number" to a.s("number"), "name" to a.s("channel"), "logo" to a.s("logo")), a, System.currentTimeMillis() / 1000, r?.optBoolean("owner") == true) { picked = null } }
    series?.let { a -> RecordChoices(a.s("guid"), null, airingName(a)) { series = null } }
}

/** One channel's programmes, a day at a time. */
@Composable
fun ChannelList(c0: JSONObject, close: () -> Unit) {
    var from by remember { mutableLongStateOf(guideStartAt(System.currentTimeMillis() / 1000)) }
    var g by remember { mutableStateOf<JSONObject?>(null) }; var picked by remember { mutableStateOf<JSONObject?>(null) }; val nav = LocalNav.current
    LaunchedEffect(from, Api.changes) { Api.run { g = Api.get("guide", "channel" to c0.s("id"), "hours" to "24", "from" to from.toString()) } }
    val c = g?.list("channels")?.firstOrNull() ?: c0; val now = g?.optLong("now") ?: (System.currentTimeMillis() / 1000)
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text(c.s("number") + " " + c.s("name")) }, text = {
        LazyColumn(Modifier.heightIn(max = 560.dp)) {
            item { Row(Modifier.horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
                Button({ close(); nav.start(Play("", channel = c)) }, Modifier.focusRing()) { Text("Watch") }
                OutlinedButton({ from -= 86400 }, Modifier.focusRing(), enabled = from > now - 6 * 3600) { Text("Earlier") }; OutlinedButton({ from = guideStartAt(now) }, Modifier.focusRing()) { Text("Now") }; OutlinedButton({ from += 86400 }, Modifier.focusRing()) { Text("Later") }
            } }
            if (g == null) item { Dim("Loading…") }
            items(c.list("airings")) { a ->
                val on = a.optLong("begins") <= now && a.optLong("ends") > now
                Row(Modifier.fillMaxWidth().alpha(if (a.optLong("ends") <= now) 0.55f else 1f).focusRing().clickable { picked = a }.padding(vertical = 8.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                    Text(dayTime(a.optLong("begins")), Modifier.width(130.dp))
                    Column(Modifier.weight(1f)) { Row(verticalAlignment = Alignment.CenterVertically) { if (a.s("sub").isNotEmpty()) RecTag(a.optBoolean("series")); Text(airingName(a), fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis) }; Dim(airingAbout(a), lines = 1) }
                    if (on) Text("On now", color = MaterialTheme.colorScheme.primary)
                }
            }
        }
    })
    picked?.let { a -> Programme(c, a, now, g?.optBoolean("owner") == true) { picked = null } }
}

fun guideStartAt(t: Long) = t - t % 1800 - 1800

/** The DVR page: recording now, scheduled by day, series rules in priority
 *  order, what was recorded, and what failed. */
@Composable
fun RecordingsPage() = Loading("dvr" to Live.all, { Api.get("recordings") }) { r ->
    val now = r.optLong("now"); val may = r.optBoolean("canRecord"); val nav = LocalNav.current
    val sched = r.list("scheduled"); val on = sched.filter { it.optLong("begins") <= now && it.optLong("ends") > now }; val soon = sched.filter { it.optLong("begins") > now }
    val rules = r.list("rules").sortedBy { it.optInt("order") }; val old = rules.filter { it.s("state") == "old" && it.s("sub").isNotEmpty() }
    val recorded = r.list("recorded"); val failed = r.list("failed"); val clashes = sched.count { it.optBoolean("clash") && it.optLong("ends") > now }
    var tab by rememberSaveable { mutableStateOf("planned") }
    var change by remember { mutableStateOf<JSONObject?>(null) }; var others by remember { mutableStateOf<JSONObject?>(null) }
    var removing by remember { mutableStateOf<JSONObject?>(null) }; var removingOld by remember { mutableStateOf(false) }; var skipping by remember { mutableStateOf<JSONObject?>(null) }
    @Composable fun line(a: JSONObject) = Column {
        Row(Modifier.fillMaxWidth().padding(vertical = 9.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
            Text(if (a.optLong("begins") <= now) "Until " + time(a.optLong("ends")) else time(a.optLong("begins")), Modifier.width(90.dp)); ChannelLogo(a.s("logo"))
            Column(Modifier.weight(1f)) {
                Text(airingName(a), fontWeight = FontWeight.Medium); Dim(listOf(airingAbout(a), channelName(a), if (a.optBoolean("series")) "Series" else "Just this one").filter { it.isNotEmpty() }.joinToString(" · "))
                if (a.optBoolean("clash")) Text("⚠ Clash: more recordings at this time than tuners. One will be missed.", color = Red)
            }
        }
        Row(Modifier.horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
            if (may && a.optBoolean("clash") && a.s("guid").isNotEmpty()) OutlinedButton({ others = a }, Modifier.focusRing()) { Text("Other showings") }
            if (may && a.optLong("begins") > now && (a.optBoolean("series") && a.s("op").isNotEmpty() || !a.optBoolean("series") && a.s("sub").isNotEmpty() && a.s("sub") != "?")) OutlinedButton({ skipping = a }, Modifier.focusRing()) { Text(if (a.optBoolean("series")) "Skip this one" else "Don’t record") }
        }
        HorizontalDivider()
    }
    LazyColumn(contentPadding = PaddingValues(16.dp, 0.dp, 16.dp, 24.dp)) {
        item {
            Row(Modifier.padding(top = 12.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) { OutlinedButton({ nav.top("live") }, Modifier.focusRing()) { Text("Open the guide") }; Dim((if (r.optInt("tuners") > 0) "${on.size} of ${r.optInt("tuners")} tuners recording now." else "${on.size} recording now.") + if (clashes == 0) " No clashes." else "") }
            if (clashes > 0) Text("⚠ $clashes recordings clash", color = Red)
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(vertical = 10.dp), Arrangement.spacedBy(8.dp)) {
                listOf("now" to "Recording now" + (if (on.isEmpty()) "" else " (${on.size})"), "planned" to "Scheduled (${soon.size})", "rules" to "Series rules (${rules.size})", "done" to "Recorded" + (if (recorded.isEmpty()) "" else " (${recorded.size})"), "failed" to "Failed" + (if (failed.isEmpty()) "" else " (${failed.size})")).forEach { (k, n) ->
                    if (tab == k) Button({ tab = k }, Modifier.focusRing()) { Text(n) } else OutlinedButton({ tab = k }, Modifier.focusRing()) { Text(n) }
                }
            }
        }
        when (tab) {
            "now" -> if (on.isEmpty()) item { Dim("Nothing is recording now.") } else items(on) { line(it) }
            "rules" -> {
                item { Dim("In order of priority: when two clash, the one higher up records. Active: something is planned. Waiting: nothing planned, but there were episodes in the last year. Old: nothing for over a year.") }
                if (may && old.isNotEmpty()) item { OutlinedButton({ removingOld = true }, Modifier.focusRing().padding(top = 8.dp)) { Text("Remove the ${old.size} old rules", color = Red) } }
                if (rules.isEmpty()) item { Dim("No series rules yet. In the guide, tap a show and choose Record the series.") }
                items(rules.size) { i ->
                    val x = rules[i]
                    Column(Modifier.alpha(if (x.s("state") == "old") 0.65f else 1f)) {
                        Row(Modifier.padding(top = 10.dp), verticalAlignment = Alignment.CenterVertically) { Text(x.s("title"), fontWeight = FontWeight.Medium); Spacer(Modifier.width(8.dp)); Text(mapOf("active" to "Active", "waiting" to "Waiting", "old" to "Old")[x.s("state")] ?: "", style = MaterialTheme.typography.labelMedium, color = if (x.s("state") == "active") MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant) }
                        Dim(listOf(x.s("airings"), if (x.s("state") == "active") "Next: " + dayTime(x.optLong("next")) else if (x.optLong("last") > 0) "Last episode " + DateFormat.getDateInstance().format(Date(x.optLong("last") * 1000)) else "Nothing in your library yet").filter { it.isNotEmpty() }.joinToString(" · "))
                        Dim("Goes to " + x.s("library").ifEmpty { "Plex’s choice" } + (if (x.s("folder").isNotEmpty()) " · " + x.s("folder") else ""))
                        if (may && x.s("sub").isNotEmpty()) Row(Modifier.horizontalScroll(rememberScrollState()).padding(vertical = 6.dp), Arrangement.spacedBy(8.dp)) {
                            fun move(after: String) = Api.run({ Api.changes++ }) { Api.post("dvr/move", "sub" to x.s("sub"), "after" to after) }
                            OutlinedButton({ move(if (i >= 2) rules[i - 2].s("sub") else "") }, Modifier.focusRing(), enabled = i > 0) { Text("↑ Higher") }
                            OutlinedButton({ move(rules[i + 1].s("sub")) }, Modifier.focusRing(), enabled = i < rules.size - 1) { Text("↓ Lower") }
                            OutlinedButton({ change = x }, Modifier.focusRing()) { Text("Change…") }
                            OutlinedButton({ removing = x }, Modifier.focusRing()) { Text("Remove", color = Red) }
                        }
                        HorizontalDivider()
                    }
                }
            }
            "done" -> {
                item { Dim("What came into your library for these rules in the last 30 days. Open one to watch it, or to delete it (that always asks first).") }
                if (recorded.isEmpty()) item { Dim("Nothing in the last 30 days.", Modifier.padding(top = 8.dp)) }
                else items(recorded.chunked(3)) { row -> Row(Modifier.fillMaxWidth().padding(top = 10.dp), Arrangement.spacedBy(8.dp)) { row.forEach { Poster(it.card(), Modifier.weight(1f).widthIn(max = 180.dp)) }; repeat(3 - row.size) { Spacer(Modifier.weight(1f)) } } }
            }
            "failed" -> if (failed.isEmpty()) item { Dim("Nothing has failed lately.") } else items(failed) { a ->
                Column { Row(Modifier.fillMaxWidth().padding(vertical = 9.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { Text(dayTime(a.optLong("begins")), Modifier.width(130.dp)); Column(Modifier.weight(1f)) { Text(airingName(a), fontWeight = FontWeight.Medium); Dim(listOf(airingAbout(a), channelName(a), "Plex says: " + a.s("status")).filter { it.isNotEmpty() }.joinToString(" · ")) } }
                    if (may && a.s("guid").isNotEmpty()) OutlinedButton({ others = a }, Modifier.focusRing()) { Text("Find another showing") }; HorizontalDivider() }
            }
            else -> {
                if (soon.isEmpty()) item { Dim("Nothing is set to record. Find something in the guide and tap Record.") }
                soon.groupBy { day(it.optLong("begins")) }.forEach { (d, l) -> item { Head(d, Modifier.padding(top = 18.dp)) }; items(l) { line(it) } }
            }
        }
    }
    change?.let { x -> RecordChoices(null, x.s("sub"), x.s("title")) { change = null } }
    others?.let { a -> OtherShowings(a) { others = null } }
    removing?.let { x -> AlertDialog({ removing = null }, { TextButton({ removing = null; Api.run({ Api.changes++ }) { Api.post("unrecord", "sub" to x.s("sub")); Api.notice = "“${x.s("title")}” won’t record any more." } }, Modifier.focusRing()) { Text("Stop recording", color = Red) } },
        dismissButton = { TextButton({ removing = null }, Modifier.focusRing()) { Text("Keep it") } }, title = { Text("Stop recording “${x.s("title")}”?") }, text = { Text("What is already recorded stays.") }) }
    if (removingOld) AlertDialog({ removingOld = false }, { TextButton({ removingOld = false; Api.run({ Api.changes++ }) { old.forEach { Api.post("unrecord", "sub" to it.s("sub")) }; Api.notice = "Removed the old rules." } }, Modifier.focusRing()) { Text("Remove ${old.size} rules", color = Red) } },
        dismissButton = { TextButton({ removingOld = false }, Modifier.focusRing()) { Text("Keep them") } }, title = { Text("Remove all ${old.size} old rules?") }, text = { Text(old.joinToString(", ") { it.s("title") } + ". What is already recorded stays.") })
    skipping?.let { a -> AlertDialog({ skipping = null }, { TextButton({ skipping = null; Api.run({ Api.changes++ }) { if (a.optBoolean("series")) Api.post("dvr/skip", "op" to a.s("op")) else Api.post("unrecord", "sub" to a.s("sub")); Api.notice = "It won’t record." } }, Modifier.focusRing()) { Text("Don’t record it", color = Red) } },
        dismissButton = { TextButton({ skipping = null }, Modifier.focusRing()) { Text("Keep it") } }, title = { Text("Don’t record " + airingName(a) + "?") }, text = { if (a.optBoolean("series")) Text("The rest of the series still records.") }) }
}
