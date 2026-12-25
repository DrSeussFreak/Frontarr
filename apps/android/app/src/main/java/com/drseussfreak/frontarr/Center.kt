package com.drseussfreak.frontarr

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

// BackTrackarr's notices and requests, as the web app shows them. Everything is
// kept and decided in BackTrackarr; its permissions say who sees what.

object Center {
    /** What BackTrackarr lets this person see: notices, requests, manage, and how many notices are new. */
    var info by mutableStateOf(JSONObject())
    /** A notice to open, from a tap on its phone notification. */
    var openNotice by mutableStateOf(0L)
    fun refresh() = Api.scope.launch { info = runCatching { Api.get("center") }.getOrDefault(JSONObject()) }
    val notices get() = info.optBoolean("notices")
    val requests get() = info.optBoolean("requests")

    /** Phone notifications for BackTrackarr's notices: off until switched on in Settings. */
    fun phoneOn() = Api.prefs.getBoolean("btNotices", false)

    /** Called by News every quarter hour or so. Only new ones, and never on the first look. */
    fun look(c: Context) {
        if (!phoneOn()) return
        val d = runCatching { runBlocking { Api.get("notices") } }.getOrNull() ?: return
        val items = d.list("items").filter { !it.optBoolean("dismissed") && it.optJSONObject("kind")?.s("state").let { s -> s != "muted" && s != "paused" } }
        val last = Api.prefs.getLong("btNoticeLast", -1)
        val newest = items.maxOfOrNull { it.optLong("id") } ?: 0
        if (last >= 0) {
            val nm = c.getSystemService(NotificationManager::class.java)
            nm.createNotificationChannel(NotificationChannel("btnotices", "BackTrackarr notices", NotificationManager.IMPORTANCE_DEFAULT))
            nm.createNotificationChannel(NotificationChannel("btquiet", "BackTrackarr notices, posted silently", NotificationManager.IMPORTANCE_LOW))
            for (n in items.filter { it.optLong("id") > last }.take(5)) {
                val id = n.optLong("id")
                val open = PendingIntent.getActivity(c, id.toInt(), Intent(c, MainActivity::class.java).putExtra("notice", id), PendingIntent.FLAG_IMMUTABLE)
                val quiet = n.optJSONObject("kind")?.s("state") == "silent"
                nm.notify("btnotice", id.toInt(), android.app.Notification.Builder(c, if (quiet) "btquiet" else "btnotices").setSmallIcon(android.R.drawable.stat_notify_more)
                    .setContentTitle(n.s("title")).setContentText(listOf(n.s("from"), n.s("description")).filter { it.isNotEmpty() }.joinToString(" · ")).setContentIntent(open).setAutoCancel(true).build())
            }
        }
        if (newest > last) Api.prefs.edit().putLong("btNoticeLast", newest).apply()
    }
}

fun whenAt(t: Long): String = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT).format(Date(t * 1000))
private val kindStates = mapOf("silent" to "Posted silently", "paused" to "Paused", "muted" to "Muted")

@Composable
fun NoticesPage() {
    var show by remember { mutableStateOf("") }
    var open by remember { mutableStateOf(Center.openNotice) }
    LaunchedEffect(Center.openNotice) { if (Center.openNotice > 0) { open = Center.openNotice; Center.openNotice = 0 } }
    Loading(show, { Api.get("notices", "seen" to "1", "show" to show).also { Center.info = Center.info.copy().put("unread", 0) } }) { d ->
        val gone = remember(d) { mutableStateListOf<Long>() }
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            item {
                Column(Modifier.padding(16.dp, 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Dim("What BackTrackarr has sent. Tap one to dismiss it, pause its kind for a while, post it silently or mute it.")
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        listOf("" to "To do", "dismissed" to "Dismissed", "all" to "All").forEach { (k, t) -> FilterChip(k == show, { show = k }, { Text(t) }, Modifier.focusRing()) }
                    }
                }
            }
            val items = d.list("items").filter { it.optLong("id") !in gone }
            if (items.isEmpty()) item { Empty(if (show.isEmpty()) "All done: no notices to look at." else "Nothing here.") }
            items(items, key = { it.optLong("id") }) { n ->
                Row(Modifier.fillMaxWidth().clickable { open = n.optLong("id") }.focusRing().padding(16.dp, 10.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(n.s("title"), fontWeight = FontWeight.Bold, color = if (n.optBoolean("new")) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface)
                        Dim(listOf(n.s("from"), whenAt(n.optLong("at")), kindStates[n.optJSONObject("kind")?.s("state")] ?: "", if (n.s("status") == "not sent") "Not sent" else "").filter { it.isNotEmpty() }.joinToString(" · "))
                    }
                    if (!n.optBoolean("dismissed")) TextButton({ Api.run { Api.post("notices/${n.optLong("id")}", "do" to "dismiss"); gone += n.optLong("id"); Api.notice = "Dismissed." } }, Modifier.focusRing()) { Text("Dismiss") }
                }
            }
        }
    }
    if (open > 0) NoticeSheet(open) { open = 0; Api.changes++ }
}

/** One notice, with what can be done about it. */
@Composable
fun NoticeSheet(id: Long, close: () -> Unit) {
    var n by remember { mutableStateOf<JSONObject?>(null) }
    var pause by remember { mutableStateOf("pause:1h") }
    LaunchedEffect(id) { Api.attempt { n = Api.get("notices/$id") }.let { if (!it) close() } }
    val context = LocalContext.current
    val x = n ?: return
    val k = x.optJSONObject("kind")
    val act: (String, Boolean) -> Unit = { what, shut -> Api.run { val r = Api.post("notices/$id", "do" to what); Api.notice = r.s("message").ifEmpty { "Done." }; r.optJSONObject("notice")?.let { n = it }; if (shut) close() } }
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text(x.s("title")) }, text = {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Dim(listOf(x.s("from"), whenAt(x.optLong("at")), if (x.s("status") == "not sent") "Not sent" + (if (x.s("why").isNotEmpty()) ": " + x.s("why") else "") else "", if (x.optBoolean("dismissed")) "Dismissed" else "").filter { it.isNotEmpty() }.joinToString(" · "))
            if (x.s("description").isNotEmpty()) Text(x.s("description"))
            x.optJSONArray("fields")?.let { f -> for (i in 0 until f.length()) f.optJSONArray(i)?.let { Text(it.optString(0) + ": " + it.optString(1), style = MaterialTheme.typography.bodyMedium) } }
            if (x.s("link").startsWith("https://") || x.s("link").startsWith("http://")) TextButton({ runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(x.s("link")))) } }, Modifier.focusRing()) { Text("Open the page it’s about") }
            if (x.optBoolean("dismissed")) OutlinedButton({ act("undo", false) }, Modifier.focusRing()) { Text("Bring it back") } else Button({ act("dismiss", true) }, Modifier.focusRing()) { Text("Dismiss") }
            if (k != null) {
                Head("Notices like this one")
                val state = when (k.s("state")) { "paused" -> if (k.optLong("until") > 0) "Paused until " + whenAt(k.optLong("until")) + "." else "Paused until you turn it back on."; "muted" -> "Muted: it isn’t sent anywhere."; "silent" -> "Posted silently: no ping."; else -> "On." }
                Text("“" + k.s("label") + "” from " + k.s("app") + ": " + state, style = MaterialTheme.typography.bodyMedium)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Choice("Pause for", listOf("pause:1h" to "1 hour", "pause:8h" to "8 hours", "pause:1d" to "1 day", "pause:1w" to "1 week", "pause:forever" to "Until I turn it back on"), pause, show = true) { pause = it }
                    Spacer(Modifier.width(6.dp)); OutlinedButton({ act(pause, false) }, Modifier.focusRing()) { Text("Pause") }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (k.s("state") != "silent") OutlinedButton({ act("silent", false) }, Modifier.focusRing()) { Text("Post silently") }
                    if (k.s("state") != "muted") OutlinedButton({ act("mute", false) }, Modifier.focusRing()) { Text("Mute this kind") }
                }
                if (k.s("state") != "on" && k.s("state").isNotEmpty()) Button({ act("on", false) }, Modifier.focusRing()) { Text("Turn back on") }
            }
        }
    })
}

@Composable
fun RequestsPage() {
    var all by remember { mutableStateOf(false) }
    var asking by remember { mutableStateOf(false) }
    Loading(all, { Api.get("requests", *(if (all) arrayOf("all" to "1") else emptyArray<Pair<String, String>>())) }) { d ->
        val manage = d.optBoolean("manage")
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            item {
                Column(Modifier.padding(16.dp, 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Dim("Ask for a movie or show, a download or more access. " + if (manage) "Answer what others ask under Everyone’s." else "You’ll see the answer here.")
                    Button({ asking = true }, Modifier.focusRing()) { Text("Ask for something") }
                    if (manage) Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(!all, { all = false }, { Text("Mine") }, Modifier.focusRing()); FilterChip(all, { all = true }, { Text("Everyone’s") }, Modifier.focusRing())
                    }
                }
            }
            val items = d.list("items")
            if (items.isEmpty()) item { Empty(if (all) "Nobody has asked for anything." else "You haven’t asked for anything yet.") }
            items(items, key = { it.optLong("id") }) { r -> RequestRow(r, all && manage) }
        }
        if (asking) AskDialog("", "", "", d) { asking = false; Api.changes++ }
    }
}

@Composable
private fun RequestRow(r: JSONObject, answering: Boolean) {
    var note by remember { mutableStateOf("") }
    val id = r.optLong("id")
    val answer: (String) -> Unit = { what -> Api.run({ Api.changes++ }) { Api.notice = Api.post("requests/$id/$what", "answer" to note.trim()).s("message").ifEmpty { "Done." } } }
    Column(Modifier.fillMaxWidth().padding(16.dp, 10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(r.s("title").ifEmpty { r.s("perm_label").ifEmpty { r.s("kind_label") } }, Modifier.weight(1f), fontWeight = FontWeight.Bold)
            val st = mapOf("waiting" to "Waiting", "approved" to "Approved", "denied" to "Turned down")[r.s("status")] ?: r.s("status")
            Text(st, color = if (r.s("status") == "waiting") MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.labelLarge)
        }
        Dim(listOf(r.s("kind_label"), if (answering && !r.optBoolean("mine")) r.s("who") else "", whenAt(r.optLong("created_at"))).filter { it.isNotEmpty() }.joinToString(" · "))
        if (r.s("detail").isNotEmpty()) Text(r.s("detail"), style = MaterialTheme.typography.bodyMedium)
        if (r.s("answer").isNotEmpty()) Dim("Answer: " + r.s("answer"))
        if (r.s("status") == "waiting") {
            if (answering) {
                OutlinedTextField(note, { note = it }, Modifier.fillMaxWidth(), label = { Text("A note to them (optional)") }, singleLine = true)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button({ answer("approve") }, Modifier.focusRing()) { Text("Approve") }; OutlinedButton({ answer("deny") }, Modifier.focusRing()) { Text("Turn down") }
                }
            } else if (r.optBoolean("mine")) TextButton({ answer("cancel") }, Modifier.focusRing()) { Text("Take back") }
        }
    }
}

/** Sends a request to BackTrackarr. An empty kind lets the person pick. */
@Composable
fun AskDialog(kind: String, title: String, hint: String, given: JSONObject? = null, close: () -> Unit) {
    var d by remember { mutableStateOf(given) }
    LaunchedEffect(Unit) { if (d == null) Api.attempt { d = Api.get("requests") }.let { if (!it) close() } }
    val info = d ?: return
    var what by remember { mutableStateOf(kind.ifEmpty { "title" }) }
    var name by remember { mutableStateOf(title) }
    var note by remember { mutableStateOf("") }
    val askable = info.list("askable")
    var perm by remember { mutableStateOf(askable.firstOrNull()?.s("key") ?: "") }
    val kinds = info.list("kinds")
    val access = what == "access"
    AlertDialog(close, {
        TextButton({
            if (!access && name.isBlank() || access && perm.isEmpty()) { Api.notice = "Say what you’d like."; return@TextButton }
            Api.run(close) {
                val r = Api.post("requests", "kind" to what, "title" to if (access) "" else name.trim(), "detail" to note.trim(), "perm" to if (access) perm else null)
                Api.notice = if (r.optBoolean("approved")) "Sent, and approved automatically." else "Sent. The answer shows under Requests."
            }
        }, Modifier.focusRing()) { Text("Send") }
    }, dismissButton = { TextButton(close) { Text("Cancel") } }, title = { Text(if (kind.isEmpty()) "Ask for something" else "Ask for this") }, text = {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (kind.isEmpty()) Choice("What", kinds.map { it.s("key") to it.s("label") }, what, show = true) { what = it }
            kinds.firstOrNull { it.s("key") == what }?.let { Dim(it.s("hint")) }
            if (access) { if (askable.isEmpty()) Dim("You can already do everything that can be asked for.") else Choice("Access to", askable.map { it.s("key") to it.s("label") }, perm, show = true) { perm = it } }
            else OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), label = { Text("Title") }, singleLine = true)
            OutlinedTextField(note, { note = it }, Modifier.fillMaxWidth(), label = { Text("A note") }, placeholder = { Text(hint.ifEmpty { "Anything that helps" }) }, minLines = 2)
        }
    })
}
