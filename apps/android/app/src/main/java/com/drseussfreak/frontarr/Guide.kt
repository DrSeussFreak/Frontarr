package com.drseussfreak.frontarr

import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.draw.clip
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil.compose.AsyncImage
import org.json.JSONObject
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

private val RecRed = Color(0xffe5484d)
private fun guideStart(t: Long) = t - t % 1800 - 1800
private fun midnight(t: Long) = Calendar.getInstance().apply { timeInMillis = t * 1000; set(Calendar.HOUR_OF_DAY, 0); set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0); set(Calendar.MILLISECOND, 0) }.timeInMillis / 1000
private fun dayName(t: Long, now: Long): String { val d = ((midnight(t) - midnight(now)) / 86400.0).let { Math.round(it) }; return when (d) { 0L -> "Today"; 1L -> "Tomorrow"; else -> SimpleDateFormat("EEE MMM d", Locale.getDefault()).format(Date(t * 1000)) } }

/** A channel's logo from Plex's guide. */
@Composable
fun ChannelLogo(path: String, modifier: Modifier = Modifier) = Box(modifier.size(48.dp, 32.dp), Alignment.Center) { Api.image(path, "guide")?.let { AsyncImage(it, null, Modifier.fillMaxSize(), contentScale = ContentScale.Fit) } }

/** The full guide: channels down, six hours across, a line at now, the days Plex has. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun GuidePage() {
    var from by rememberSaveable { mutableLongStateOf(guideStart(System.currentTimeMillis() / 1000)) }
    var picked by remember { mutableStateOf<Pair<JSONObject, JSONObject>?>(null) }
    var filter by rememberSaveable { mutableStateOf(Api.prefs.getString("guideFilter", "") ?: "") }
    var query by rememberSaveable { mutableStateOf("") }; var searching by remember { mutableStateOf<String?>(null) }
    var choosing by remember { mutableStateOf(false) }; var menu by remember { mutableStateOf<JSONObject?>(null) }; var oneChannel by remember { mutableStateOf<JSONObject?>(null) }
    val nav = LocalNav.current
    fun fits(a: JSONObject) = filter.isEmpty() || filter == "fav" || when (filter) { "new" -> a.optBoolean("new") && a.s("type") != "movie"; "rec" -> a.s("sub").isNotEmpty(); else -> a.s("kind") == filter }
    val span = 6 * 3600L; val perHour = 220.dp; val rowH = 60.dp; val chW = 116.dp
    Loading("guide$from", { Api.get("guide", "days" to "1", "hours" to "6", "from" to from.toString()) }) { g ->
        val now = g.optLong("now"); val all = g.list("channels")
        // Hidden channels left out, favourites first, only those with something that fits.
        val chans = all.filter { !it.optBoolean("hidden") }.let { l -> if (filter == "fav") l.filter { it.optBoolean("fav") } else if (filter.isNotEmpty()) l.filter { c -> c.list("airings").any { fits(it) && it.optLong("ends") > from } } else l }.sortedByDescending { it.optBoolean("fav") }
        fun px(t: Long) = perHour * ((t.coerceIn(from, from + span) - from) / 3600f)
        if (all.isEmpty()) { Dim("Plex has no channels set up.", Modifier.padding(16.dp)); return@Loading }
        Column(Modifier.fillMaxSize()) {
            Row(Modifier.padding(12.dp, 8.dp, 12.dp, 0.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                OutlinedTextField(query, { query = it }, Modifier.weight(1f), placeholder = { Text("Find a show or film") }, singleLine = true,
                    keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(imeAction = androidx.compose.ui.text.input.ImeAction.Search), keyboardActions = androidx.compose.foundation.text.KeyboardActions(onSearch = { if (query.isNotBlank()) searching = query }))
                OutlinedButton({ if (query.isNotBlank()) searching = query }, Modifier.focusRing()) { Text("Find") }
            }
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(12.dp, 8.dp, 12.dp, 0.dp), Arrangement.spacedBy(8.dp)) {
                listOf("" to "Everything", "fav" to "★ Favourites", "film" to "Films", "sport" to "Sport", "news" to "News", "new" to "New episodes", "rec" to "Set to record").forEach { (k, n) ->
                    val set = { filter = k; Api.prefs.edit().putString("guideFilter", k).apply() }
                    if (filter == k) Button(set, Modifier.focusRing()) { Text(n) } else OutlinedButton(set, Modifier.focusRing()) { Text(n) }
                }
                TextButton({ choosing = true }, Modifier.focusRing()) { Text("Your channels…") }
            }
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(12.dp, 8.dp), Arrangement.spacedBy(8.dp)) {
                val today = midnight(now); val shown = midnight(from + 1)
                for (i in 0 until maxOf(1, g.optInt("days", 1))) {
                    val d = Calendar.getInstance().apply { timeInMillis = today * 1000; add(Calendar.DAY_OF_MONTH, i) }.timeInMillis / 1000
                    val go = { from = if (i == 0) guideStart(now) else d + 18 * 3600 }
                    if (d == shown) Button(go, Modifier.focusRing()) { Text(dayName(d, now)) } else OutlinedButton(go, Modifier.focusRing()) { Text(dayName(d, now)) }
                }
            }
            Row(Modifier.padding(horizontal = 12.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                OutlinedButton({ from = maxOf(now - 6 * 3600, from - 3 * 3600) }, Modifier.focusRing(), enabled = from > now - 6 * 3600) { Text("Earlier") }
                OutlinedButton({ from = guideStart(now) }, Modifier.focusRing()) { Text("Now") }
                OutlinedButton({ from += 3 * 3600 }, Modifier.focusRing()) { Text("Later") }
                Dim(time(from) + " to " + time(from + span) + ". Hold a channel for more.", lines = 1)
            }
            if (chans.isEmpty()) Dim(if (filter == "fav") "No favourite channels yet. Hold a channel and choose Make a favourite, or use Your channels." else "Nothing of that kind on now. Try Later, or Everything.", Modifier.padding(12.dp))
            Row(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(12.dp)) {
                Column(Modifier.width(chW), Arrangement.spacedBy(6.dp)) {
                    Spacer(Modifier.height(22.dp))
                    chans.forEach { c ->
                        Row(Modifier.height(rowH).fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(MaterialTheme.colorScheme.surfaceVariant).focusRing().combinedClickable(onClickLabel = "Watch", onLongClickLabel = "More", onLongClick = { menu = c }) { nav.start(Play("", channel = c)) }.padding(horizontal = 6.dp).semantics(true) { contentDescription = "Watch " + c.s("number") + " " + c.s("name") }, Arrangement.spacedBy(6.dp), Alignment.CenterVertically) {
                            ChannelLogo(c.s("logo"), Modifier.size(40.dp, 28.dp))
                            Column { Text((if (c.optBoolean("fav")) "★ " else "") + c.s("number"), fontWeight = FontWeight.Bold, maxLines = 1); Text(c.s("name"), style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis) }
                        }
                    }
                }
                Spacer(Modifier.width(6.dp))
                Box(Modifier.horizontalScroll(rememberScrollState())) {
                    Column(Modifier.width(px(from + span)), Arrangement.spacedBy(6.dp)) {
                        Box(Modifier.height(22.dp).fillMaxWidth()) {
                            var t = from - from % 1800; if (t < from) t += 1800
                            while (t < from + span) { Dim(time(t), Modifier.offset(x = px(t)), lines = 1); t += 1800 }
                        }
                        chans.forEach { c ->
                            Box(Modifier.height(rowH).fillMaxWidth()) {
                                c.list("airings").filter { it.optLong("ends") > from && it.optLong("begins") < from + span }.forEach { a ->
                                    val on = a.optLong("begins") <= now && a.optLong("ends") > now; val w = px(a.optLong("ends")) - px(a.optLong("begins"))
                                    Column(Modifier.offset(x = px(a.optLong("begins"))).width(maxOf(4.dp, w - 3.dp)).fillMaxHeight().clip(RoundedCornerShape(6.dp))
                                        .background(if (on) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant).alpha(if (!fits(a)) 0.3f else if (a.optLong("ends") <= now) 0.55f else 1f)
                                        .focusRing().clickable(onClickLabel = "Details") { picked = c to a }.padding(8.dp, 6.dp)) {
                                        Row(verticalAlignment = Alignment.CenterVertically) {
                                            if (a.s("sub").isNotEmpty()) Text(if (a.optBoolean("series")) "Series" else "Rec", Modifier.padding(end = 4.dp).background(RecRed, RoundedCornerShape(4.dp)).padding(horizontal = 4.dp), Color.White, style = MaterialTheme.typography.labelSmall)
                                            Text(a.s("show").ifEmpty { a.s("title") }, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                        Text(if (a.s("show").isNotEmpty() && a.s("show") != a.s("title")) a.s("title") else time(a.optLong("begins")), style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    }
                                }
                                if (now in from until from + span) Box(Modifier.offset(x = px(now)).width(2.dp).fillMaxHeight().background(RecRed))
                            }
                        }
                    }
                }
            }
        }
        picked?.let { (c, a) -> Programme(c, a, now, g.optBoolean("owner")) { picked = null } }
        if (choosing) YourChannels(all) { choosing = false }
        searching?.let { GuideSearch(it) { searching = null } }
        oneChannel?.let { ChannelList(it) { oneChannel = null } }
        menu?.let { c -> AlertDialog({ menu = null }, { TextButton({ menu = null }, Modifier.focusRing()) { Text("Close") } }, title = { Text(c.s("number") + " " + c.s("name")) }, text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Button({ menu = null; nav.start(Play("", channel = c)) }, Modifier.focusRing()) { Text("Watch") }
                OutlinedButton({ menu = null; oneChannel = c }, Modifier.focusRing()) { Text("This channel’s list") }
                OutlinedButton({ menu = null; setChannel(c.s("id"), "fav" to !c.optBoolean("fav")) }, Modifier.focusRing()) { Text(if (c.optBoolean("fav")) "Not a favourite" else "★ Make a favourite") }
                OutlinedButton({ menu = null; setChannel(c.s("id"), "hidden" to true) }, Modifier.focusRing()) { Text("Hide this channel") }
            }
        }) }
    }
}

/** A programme: what it is, and Watch, Record this one, Record the series, or stop. */
@Composable
fun Programme(c: JSONObject, a: JSONObject, now: Long, owner: Boolean, close: () -> Unit) {
    val nav = LocalNav.current; var sure by remember { mutableStateOf(false) }; var choices by remember { mutableStateOf(false) }; var changing by remember { mutableStateOf(false) }
    val on = a.optLong("begins") <= now && a.optLong("ends") > now; val over = a.optLong("ends") <= now; val series = a.optBoolean("series"); val sub = a.s("sub")
    fun act(path: String, said: String, vararg b: Pair<String, Any?>) { Api.run({ Api.changes++; close() }) { val r = Api.post(path, *b); Api.notice = r.s("message").ifEmpty { said } } }
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text(a.s("show").ifEmpty { a.s("title") }) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
            if (a.s("show").isNotEmpty() && a.s("show") != a.s("title")) Text((if (a.optInt("season") > 0) "S${a.optInt("season")} E${a.optInt("episode")} · " else "") + a.s("title"))
            Row(verticalAlignment = Alignment.CenterVertically) { ChannelLogo(c.s("logo")); Spacer(Modifier.width(8.dp)); Dim(c.s("number") + " " + c.s("name")) }
            Dim(dayName(a.optLong("begins"), now) + ", " + time(a.optLong("begins")) + " to " + time(a.optLong("ends")))
            if (a.s("summary").isNotEmpty()) Text(a.s("summary"))
            if (sub.isNotEmpty()) Text(if (series) "The series is set to record" else "Set to record", color = RecRed, fontWeight = FontWeight.Bold)
            if (on && c.s("dvr").isNotEmpty()) Button({ close(); nav.start(Play("", channel = c)) }, Modifier.focusRing()) { Text("Watch") }
            if (owner && !over && a.s("guid").isNotEmpty() && sub.isEmpty()) {
                OutlinedButton({ act("record", "It will record.", "guid" to a.s("guid"), "series" to false) }, Modifier.focusRing()) { Text(if (on) "Record the rest" else "Record this one") }
                if (a.s("show").isNotEmpty()) OutlinedButton({ choices = true }, Modifier.focusRing()) { Text("Record the series…") }
            }
            if (owner && series && a.s("op").isNotEmpty() && !on && !over) OutlinedButton({ act("dvr/skip", "It won’t record this one.", "op" to a.s("op")) }, Modifier.focusRing()) { Text("Skip this one") }
            if (owner && series && sub.isNotEmpty() && sub != "?") OutlinedButton({ changing = true }, Modifier.focusRing()) { Text("Change the series…") }
            if (owner && sub.isNotEmpty() && sub != "?") OutlinedButton({ sure = true }, Modifier.focusRing()) { Text(if (series) "Stop recording the series" else "Don’t record", color = RecRed) }
        }
    })
    if (sure) AlertDialog({ sure = false }, { TextButton({ sure = false; act("unrecord", if (series) "The series won’t record." else "It won’t record.", "sub" to sub) }, Modifier.focusRing()) { Text(if (series) "Stop recording" else "Don’t record", color = RecRed) } },
        dismissButton = { TextButton({ sure = false }, Modifier.focusRing()) { Text("Keep it") } }, title = { Text(if (series) "Stop recording “${a.s("show").ifEmpty { a.s("title") }}”?" else "Don’t record this one?") },
        text = { if (series) Text("Plex removes the whole series rule. What is already recorded stays.") })
    if (choices) RecordChoices(a.s("guid"), null, a.s("show").ifEmpty { a.s("title") }) { choices = false; close() }
    if (changing) RecordChoices(null, sub, a.s("show").ifEmpty { a.s("title") }) { changing = false; close() }
}

// RecordingsPage (the DVR page) is in Dvr.kt.
