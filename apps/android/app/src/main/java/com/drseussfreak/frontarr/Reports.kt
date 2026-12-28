package com.drseussfreak.frontarr

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.time.temporal.ChronoUnit

// Reports and dashboards, worked out by BackTrackarr for whoever is looking:
// the owner sees everyone, anyone else their own plays. The dashboards (a
// name, dates, and panels in your order) are the ones the web page saves.

private val allPanels = listOf("when" to "When", "people" to "By person", "libraries" to "By library", "top" to "Most watched", "devices" to "By device", "clock" to "Time of day and day of the week",
    "streams" to "Direct or converted", "never" to "Never watched", "added" to "Added", "storage" to "Storage")
private val ranges = listOf("7" to "Last 7 days", "30" to "Last 30 days", "90" to "Last 90 days", "year" to "This year", "lastyear" to "Last year", "all" to "All time", "custom" to "Choose dates…")
private val sent = listOf(Triple("direct", "Sent as it is", "The file went to the device untouched. Best picture, least work for the server."), Triple("repack", "Repackaged", "Same picture and sound, put in a wrapper the device can open. Hardly any work."), Triple("converted", "Converted", "The server re-made the picture or sound while playing. Uses the most power, and can look worse."))
private val weekdays = listOf("Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat")

private data class Board(val name: String = "Everything", val range: String = "30", val from: String = "", val to: String = "", val panels: List<String> = allPanels.map { it.first }) {
    fun json() = obj("name" to name, "range" to range, "from" to from, "to" to to, "panels" to JSONArray(panels))
    fun dates(): Pair<LocalDate, LocalDate> {
        val now = LocalDate.now()
        return when (range) {
            "7" -> now.minusDays(6) to now
            "90" -> now.minusDays(89) to now
            "year" -> now.withDayOfYear(1) to now
            "lastyear" -> LocalDate.of(now.year - 1, 1, 1) to LocalDate.of(now.year - 1, 12, 31)
            "all" -> LocalDate.of(now.year - 20, 1, 1) to now
            "custom" -> runCatching { LocalDate.parse(from) to LocalDate.parse(to) }.getOrDefault(now.minusDays(29) to now)
            else -> now.minusDays(29) to now
        }
    }
}
private fun boards(): Pair<List<Board>, Int> {
    val s = Api.settings.optJSONObject("reports") ?: JSONObject()
    val l = s.list("boards").map { b -> Board(b.s("name"), b.s("range"), b.s("from"), b.s("to"), b.optJSONArray("panels").strings().filter { p -> allPanels.any { it.first == p } }) }.ifEmpty { listOf(Board()) }
    return l to s.optInt("at").coerceIn(0, l.size - 1)
}
private fun saveBoards(l: List<Board>, at: Int) = Api.keep("reports", obj("boards" to JSONArray(l.map { it.json() }), "at" to at))

// Text made of several parts is translated part by part (Tr.of), and drawn as it is.
private fun counted(n: Int, one: String) = "%,d ".format(n) + Tr.of(if (n == 1) one else one + "s")
private fun known(n: String) = if (n == "Unknown") Tr.of(n) else n
/** A name, or text already translated: titles, libraries and people are never translated. */
@Composable private fun Raw(text: String, modifier: Modifier = Modifier, dim: Boolean = false, lines: Int = Int.MAX_VALUE) = androidx.compose.material3.Text(text, modifier, if (dim) MaterialTheme.colorScheme.onSurfaceVariant else Color.Unspecified, style = if (dim) MaterialTheme.typography.bodyMedium else LocalTextStyle.current, maxLines = lines, overflow = TextOverflow.Ellipsis)
private fun num(v: Double) = if (v % 1.0 == 0.0) "%,.0f".format(v) else "%,.1f".format(v)
private fun bytesText(n: Double) = when { n >= 1e12 -> "%.2f TB".format(n / 1e12); n >= 1e9 -> "%.1f GB".format(n / 1e9); n >= 1e6 -> "%.0f MB".format(n / 1e6); else -> "%.0f KB".format(n / 1e3) }
private fun nice(d: LocalDate) = d.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM))
private fun JSONObject.day(): LocalDate? = optLong("added").takeIf { it > 0 }?.let { Instant.ofEpochSecond(it).atZone(ZoneId.systemDefault()).toLocalDate() }
private fun JSONObject.titled() = s("title") + if (optInt("year") > 0) " (${optInt("year")})" else ""
private fun kind(k: String) = when (k) { "movie" -> Tr.of("Film"); "show" -> Tr.of("TV show"); "artist" -> Tr.of("Artist"); else -> "" }
private fun JSONObject.ints(k: String) = optJSONArray(k)?.let { a -> (0 until a.length()).map { a.optInt(it) } } ?: listOf()
private fun hour(h: Int) = java.time.LocalTime.of(h, 0).format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT))

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ReportsPage() {
    Tr.turn // read, so a change of language draws the page again
    var who by rememberSaveable { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    var naming by remember { mutableStateOf("") }
    var removing by remember { mutableStateOf(false) }
    var picking by remember { mutableStateOf("") }
    var csv by remember { mutableStateOf("") }
    val context = LocalContext.current
    val save = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/csv")) { uri ->
        if (uri != null) Api.run({ Api.notice = "Saved." }) { withContext(Dispatchers.IO) { (context.contentResolver.openOutputStream(uri, "wt") ?: throw Exception("That file couldn’t be written.")).use { it.write(csv.toByteArray()) } } }
    }
    val (all, at) = boards()
    val b = all[at]
    fun edit(n: Board) = saveBoards(all.mapIndexed { i, x -> if (i == at) n else x }, at)
    val (from, to) = b.dates()
    Loading("$from/$to/$who/$again", { Api.get("reports", "from" to "$from", "to" to "$to", "who" to who) }) { d ->
        val r = d.optJSONObject("report") ?: JSONObject()
        val everyone = d.optBoolean("everyone"); val user = d.s("user")
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 24.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            item { Text(if (all.size > 1) "Reports: " + if (b.name == "Everything") Tr.of(b.name) else b.name else "Reports", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold) }
            item {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (all.size > 1) Choice("Dashboard", all.mapIndexed { i, x -> "$i" to x.name }, "$at", show = true) { saveBoards(all, it.toInt()) }
                    Choice("Dates", ranges, b.range, show = true) { edit(b.copy(range = it, from = if (it == "custom") "$from" else b.from, to = if (it == "custom") "$to" else b.to)) }
                    if (b.range == "custom") { OutlinedButton({ picking = "from" }, Modifier.focusRing()) { Text("From: " + nice(from)) }; OutlinedButton({ picking = "to" }, Modifier.focusRing()) { Text("To: " + nice(to)) } }
                    val people = d.optJSONArray("people").strings()
                    if (people.size > 1) Choice("Person", listOf("" to "Everyone") + people.map { it to Api.person(it) }, who, show = true) { who = it }
                    val off = allPanels.filter { it.first !in b.panels }
                    Choice("Dashboard options", listOf("new" to "Save as a new dashboard", "rename" to "Rename") + (if (all.size > 1) listOf("remove" to "Remove this dashboard") else listOf()) + off.map { "show:" + it.first to Tr.of("Show") + " " + Tr.of(it.second) }, "") {
                        when (it) { "new", "rename" -> naming = it; "remove" -> removing = true; else -> edit(b.copy(panels = b.panels + it.removePrefix("show:"))) }
                    }
                }
            }
            if (d.optBoolean("unlinked")) item { Text("BackTrackarr doesn’t know which plays are yours yet. Ask the owner to link you to your Plex name there.", color = MaterialTheme.colorScheme.error) }
            item { Dim((if (!everyone) "Your plays" else if (user.isEmpty()) "All plays" else Api.person(user) + "’s plays") + ", ${nice(from)} to ${nice(to)}.") }
            item {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf("%,d".format(r.optInt("plays")) to (if (r.optInt("plays") == 1) "play" else "plays"), num(r.optDouble("hours", 0.0)) to (if (r.optDouble("hours", 0.0) == 1.0) "hour" else "hours"), "%,d".format(r.optInt("titles")) to (if (r.optInt("titles") == 1) "film, show or artist" else "films, shows and artists")).forEach { (n, t) ->
                        Surface(shape = MaterialTheme.shapes.medium, tonalElevation = 2.dp) { Column(Modifier.padding(12.dp)) { Text(n, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold); Dim(t) } }
                    }
                }
            }
            items(b.panels.filter { it != "people" || everyone || r.list("people").size > 1 }, key = { it }) { id ->
                val i = b.panels.indexOf(id); val title = allPanels.first { it.first == id }.second; val rows = csvRows(id, d, r).mapIndexed { k, l -> if (k == 0) l.map { Tr.of(it) } else l }
                Column(Modifier.fillMaxWidth().padding(top = 12.dp), Arrangement.spacedBy(6.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Head(title, Modifier.weight(1f))
                        Choice("Options", listOfNotNull(if (rows.size > 1) "csv" to "Save as CSV" else null, if (i > 0) "up" to "Move up" else null, if (i < b.panels.size - 1) "down" to "Move down" else null, "hide" to "Hide"), "", modifier = Modifier.semantics { contentDescription = Tr.of("Options for " + Tr.of(title)) }) {
                            fun swap(j: Int) = edit(b.copy(panels = b.panels.toMutableList().apply { val x = this[i]; this[i] = this[j]; this[j] = x }))
                            when (it) {
                                "csv" -> { csv = "\ufeff" + rows.joinToString("\r\n") { l -> l.joinToString(",") { c -> if (c.any { it in "\",\r\n" }) "\"" + c.replace("\"", "\"\"") + "\"" else c } } + "\r\n"
                                    runCatching { save.launch("frontarr-$id-$from-to-$to.csv") }.onFailure { Api.notice = "This device has nowhere to save files." } }
                                "up" -> swap(i - 1)
                                "down" -> swap(i + 1)
                                "hide" -> edit(b.copy(panels = b.panels - id))
                            }
                        }
                    }
                    Panel(id, d, r, from, to, b.range == "all") { again++ }
                }
            }
        }
    }
    if (naming.isNotEmpty()) {
        var n by remember(naming) { mutableStateOf(if (naming == "rename") b.name else "") }
        AlertDialog({ naming = "" }, title = { Text(if (naming == "new") "Name for the new dashboard" else "New name") }, text = { OutlinedTextField(n, { n = it.take(60) }, singleLine = true, label = { Text("Name") }) },
            confirmButton = { TextButton({ val t = n.trim(); if (naming == "new") saveBoards(all + b.copy(name = t), all.size) else edit(b.copy(name = t)); naming = "" }, enabled = n.isNotBlank()) { Text("Save") } }, dismissButton = { TextButton({ naming = "" }) { Text("Cancel") } })
    }
    if (removing) AlertDialog({ removing = false }, title = { Text("Remove the dashboard “${b.name}”?") }, text = { Text("The plays themselves stay.") },
        confirmButton = { TextButton({ saveBoards(all.filterIndexed { i, _ -> i != at }, 0); removing = false }) { Text("Remove") } }, dismissButton = { TextButton({ removing = false }) { Text("Cancel") } })
    if (picking.isNotEmpty()) {
        @OptIn(ExperimentalMaterial3Api::class)
        key(picking) {
            val state = rememberDatePickerState((if (picking == "from") from else to).atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli())
            DatePickerDialog({ picking = "" }, confirmButton = { TextButton({
                state.selectedDateMillis?.let { ms -> val x = Instant.ofEpochMilli(ms).atZone(ZoneOffset.UTC).toLocalDate()
                    val f = if (picking == "from") x else minOf(from, x); val t = if (picking == "to") x else maxOf(to, x); edit(b.copy(from = "$f", to = "$t")) }
                picking = ""
            }) { Text("Use this date") } }, dismissButton = { TextButton({ picking = "" }) { Text("Cancel") } }) { DatePicker(state) }
        }
    }
}

@Composable
private fun Panel(id: String, d: JSONObject, r: JSONObject, from: LocalDate, to: LocalDate, allTime: Boolean, again: () -> Unit) {
    val user = d.s("user"); val everyone = d.optBoolean("everyone")
    @Composable fun plays(l: List<JSONObject>, name: (String) -> String = { it }) = if (l.isEmpty()) Dim("Nothing played in these dates.") else Lines(l.map { Triple(name(known(it.s("name"))), it.optDouble("plays"), counted(it.optInt("plays"), "play") + " · " + num(it.optDouble("hours", 0.0)) + " h") })
    when (id) {
        "when" -> { val days = r.list("days"); if (days.isEmpty()) Dim("Nothing played in these dates.") else { val o = overTime(days, if (allTime) LocalDate.parse(days[0].s("day")) else from, to); ReportBars(o.map { it.third }, o.map { it.first }, o.map { it.second }) } }
        "people" -> plays(r.list("people")) { Api.person(it) }
        "libraries" -> plays(r.list("libraries"))
        "top" -> if (r.list("top").isEmpty()) Dim("Nothing played in these dates.") else r.list("top").forEachIndexed { i, x ->
            Entry("${i + 1}. " + x.titled(), listOfNotNull(kind(x.s("kind")), counted(x.optInt("plays"), "play"), num(x.optDouble("hours", 0.0)) + " h", if (everyone && user.isEmpty()) x.optInt("people").let { "$it " + Tr.of(if (it == 1) "person" else "people") } else null)) }
        "devices" -> { plays(r.list("devices")); if (r.list("apps").isNotEmpty()) { Text("By app", fontWeight = FontWeight.Bold); plays(r.list("apps")) } }
        "clock" -> if (r.optInt("plays") == 0) Dim("Nothing played in these dates.") else { ReportBars(r.ints("byHour"), (0..23).map { if (it % 6 == 0) hour(it) else "" }, (0..23).map { hour(it) }); ReportBars(r.ints("byWeekday"), weekdays.map { Tr.of(it) }, weekdays.map { Tr.of(it) }) }
        "streams" -> { val by = r.list("streams").associate { it.s("name") to it.optInt("plays") }; val total = by.values.sum()
            if (total == 0) Dim("Nothing noted in these dates. BackTrackarr notes how each stream is sent while it plays, starting from the day it was updated to do so; older plays can’t be told apart.")
            else {
                Lines(sent.map { (k, t, _) -> val n = by[k] ?: 0; Triple(Tr.of(t), n.toDouble(), counted(n, "stream") + " · " + Math.round(n * 100.0 / total) + "%") })
                sent.forEach { (_, t, about) -> Raw(Tr.of(t) + ": " + Tr.of(about), dim = true) }
                val l = r.list("streamsByPerson"); if (l.size > 1) l.forEach { Entry(Api.person(it.s("name")), listOf(Tr.of("${it.optInt("direct")} as it is"), Tr.of("${it.optInt("repack")} repackaged"), Tr.of("${it.optInt("converted")} converted"))) }
            } }
        "never" -> { val n = r.optJSONObject("never") ?: JSONObject(); val l = n.list("items"); val m = n.optInt("movies"); val s = n.optInt("shows")
            if (l.isEmpty()) Dim("Everything has been played at least once.") else {
                Text((if (user.isEmpty()) "Nobody has played: " else if (everyone) "Never played by ${Api.person(user)}: " else "You have never played: ") + counted(m, "film") + " and " + counted(s, "show") + ".")
                Dim("The ones in the library longest come first. This doesn’t go by the dates above.")
                if (m + s > l.size) Dim("Only the first ${l.size} are listed.")
                l.forEach { Entry(it.titled(), listOfNotNull(kind(it.s("kind")), it.s("library"), it.day()?.let { x -> Tr.of("since " + nice(x)) })) }
            } }
        "added" -> { val a = r.optJSONObject("added") ?: JSONObject(); val n = listOf("movies" to "film", "episodes" to "episode", "tracks" to "song").filter { a.optInt(it.first) > 0 }
            if (n.isEmpty()) Dim("Nothing was added in these dates.") else {
                Text("Added: " + n.joinToString(", ") { counted(a.optInt(it.first), it.second) } + ".")
                Lines(a.list("libraries").map { Triple(it.s("name"), it.optDouble("plays"), "%,d ".format(it.optInt("plays")) + Tr.of("added")) })
                if (a.list("recent").isNotEmpty()) Text("Newest", fontWeight = FontWeight.Bold)
                a.list("recent").forEach { Entry(it.titled() + if (it.optInt("count") > 0) " · " + counted(it.optInt("count"), "episode") else "", listOfNotNull(it.s("library"), it.day()?.let { x -> nice(x) })) }
            } }
        "storage" -> { val s = d.optJSONObject("storage")
            if (s == null || !d.optBoolean("storageReady")) { Text("Adding up the size of every file. This takes a minute the first time."); OutlinedButton(again, Modifier.focusRing()) { Text("Look again") } } else {
                @Composable fun rooms(k: String) = Lines(s.list(k).map { Triple(it.s("name"), it.optDouble("bytes"), bytesText(it.optDouble("bytes")) + " · " + counted(it.optInt("files"), "file")) })
                Text(bytesText(s.optDouble("bytes")) + " in " + counted(s.optInt("files"), "file") + ", as Plex lists them. This doesn’t go by the dates above.")
                Text("By library", fontWeight = FontWeight.Bold); rooms("libraries")
                Text("By quality", fontWeight = FontWeight.Bold); rooms("qualities")
                val disks = d.list("disks"); if (disks.isNotEmpty()) {
                    Text("Room left on the disks", fontWeight = FontWeight.Bold)
                    Lines(disks.map { val t = it.optDouble("total"); val f = it.optDouble("free"); Triple(it.s("path"), (t - f) / t, Tr.of(bytesText(f) + " free of " + bytesText(t))) }, 1.0)
                    Dim("The bar is how full each disk is, as Sonarr and Radarr see it.")
                }
            } }
    }
}

/** Plays per day, per month when the dates are long, per year when longer still; quiet days count as 0. Short name, full name, plays. */
private fun overTime(days: List<JSONObject>, from: LocalDate, to: LocalDate): List<Triple<String, String, Int>> {
    val span = ChronoUnit.DAYS.between(from, to) + 1; val cut = if (span > 1100) 4 else if (span > 62) 7 else 10
    val m = LinkedHashMap<String, Int>(); var x = from
    while (!x.isAfter(to)) { m.putIfAbsent(x.toString().take(cut), 0); x = x.plusDays(1) }
    days.forEach { val k = it.s("day").take(cut); m[k] = (m[k] ?: 0) + it.optInt("plays") }
    val step = maxOf(1, (m.size + 7) / 8)
    return m.entries.mapIndexed { i, (k, n) -> Triple(if (i % step != 0) "" else when (cut) { 4 -> k; 7 -> LocalDate.parse("$k-01").format(DateTimeFormatter.ofPattern("MMM")); else -> k.takeLast(2).trimStart('0') }, k, n) }
}

@Composable
private fun Entry(title: String, facts: List<String>) = Column(Modifier.fillMaxWidth().padding(vertical = 3.dp)) { Raw(title); Raw(facts.filter { it.isNotEmpty() }.joinToString(" · "), dim = true) }

/** Lines with a bar: the name, the numbers, and a bar by share of the biggest. */
@Composable
private fun Lines(l: List<Triple<String, Double, String>>, top: Double? = null) {
    val most = top ?: maxOf(1.0, l.maxOfOrNull { it.second } ?: 1.0)
    l.forEach { (name, v, text) ->
        Column(Modifier.fillMaxWidth().padding(vertical = 3.dp).semantics(mergeDescendants = true) {}) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Raw(name, Modifier.weight(1f), lines = 1); Raw(text, dim = true) }
            Box(Modifier.fillMaxWidth().padding(top = 3.dp).height(7.dp).background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(4.dp))) {
                Box(Modifier.fillMaxWidth((v / most).toFloat().coerceIn(0.01f, 1f)).fillMaxHeight().background(MaterialTheme.colorScheme.primary, RoundedCornerShape(4.dp)))
            }
        }
    }
}

@Composable
private fun ReportBars(v: List<Int>, names: List<String>, full: List<String>) {
    val top = maxOf(1, v.maxOrNull() ?: 1)
    Column {
        Row(Modifier.fillMaxWidth().height(110.dp), Arrangement.spacedBy(if (v.size > 20) 2.dp else 4.dp), Alignment.Bottom) {
            v.forEachIndexed { i, n -> Box(Modifier.weight(1f).fillMaxHeight(maxOf(0.02f, n.toFloat() / top)).background(MaterialTheme.colorScheme.primary, RoundedCornerShape(topStart = 3.dp, topEnd = 3.dp)).semantics { contentDescription = "${full[i]}: " + counted(n, "play") }) }
        }
        // Names are wider than a thin bar: each takes the room up to the next one.
        Row(Modifier.fillMaxWidth()) {
            var i = 0
            while (i < names.size) { var j = i + 1; while (j < names.size && names[j].isEmpty()) j++; Box(Modifier.weight((j - i).toFloat())) { Text(names[i], style = MaterialTheme.typography.bodySmall, maxLines = 1, color = MaterialTheme.colorScheme.onSurfaceVariant) }; i = j }
        }
    }
}

private fun csvRows(id: String, d: JSONObject, r: JSONObject): List<List<String>> {
    fun rows(first: String, l: List<JSONObject>, name: (String) -> String = { it }) = listOf(listOf(first, "Plays", "Hours")) + l.map { listOf(name(it.s("name")), it.s("plays"), it.s("hours")) }
    fun things(l: List<JSONObject>, date: String) = listOf(listOf("Title", "Year", "Kind", "Episodes", "Library", date)) + l.map { listOf(it.s("title"), it.s("year"), kind(it.s("kind")), it.s("count"), it.s("library"), it.day()?.toString() ?: "") }
    return when (id) {
        "when" -> listOf(listOf("Day", "Plays", "Hours")) + r.list("days").map { listOf(it.s("day"), it.s("plays"), it.s("hours")) }
        "people" -> rows("Person", r.list("people")) { Api.person(it) }
        "libraries" -> rows("Library", r.list("libraries"))
        "top" -> listOf(listOf("Title", "Year", "Kind", "Plays", "Hours", "People")) + r.list("top").map { listOf(it.s("title"), it.s("year"), kind(it.s("kind")), it.s("plays"), it.s("hours"), it.s("people")) }
        "devices" -> listOf(listOf("Device or app", "Kind", "Plays", "Hours")) + listOf("devices" to "Device", "apps" to "App").flatMap { (k, t) -> r.list(k).map { listOf(known(it.s("name")), Tr.of(t), it.s("plays"), it.s("hours")) } }
        "clock" -> if (r.optInt("plays") == 0) listOf() else listOf(listOf("When", "Plays")) + r.ints("byHour").mapIndexed { i, n -> listOf(hour(i), "$n") } + r.ints("byWeekday").mapIndexed { i, n -> listOf(Tr.of(weekdays[i]), "$n") }
        "streams" -> listOf(listOf("Person", "Sent as it is", "Repackaged", "Converted")) + r.list("streamsByPerson").map { listOf(Api.person(it.s("name")), it.s("direct"), it.s("repack"), it.s("converted")) }
        "never" -> things(r.optJSONObject("never")?.list("items") ?: listOf(), "In the library since")
        "added" -> things(r.optJSONObject("added")?.list("recent") ?: listOf(), "Added")
        else -> d.optJSONObject("storage")?.let { s -> listOf(listOf("Library or quality", "Kind", "Bytes", "Files")) + listOf("libraries" to "Library", "qualities" to "Quality").flatMap { (k, t) -> s.list(k).map { listOf(it.s("name"), Tr.of(t), it.s("bytes"), it.s("files")) } } } ?: listOf()
    }
}
