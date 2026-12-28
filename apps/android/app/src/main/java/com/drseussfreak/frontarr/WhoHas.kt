package com.drseussfreak.frontarr

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

// Who has downloaded what, on every device: the same as the web's
// "Everyone's, on every device" tab. The owner (and anyone with "See
// everyone's downloads" in BackTrackarr) sees everyone's; anyone else sees
// their own. Removing asks first, and the device deletes the file the next
// time Frontarr opens on it. Hidden libraries never show: BackTrackarr
// leaves them out.

/** Downloads, with a switch between this phone and every device. */
@Composable
fun DownloadsTabs() {
    val signedIn = Api.me?.optBoolean("signedIn") == true
    var all by remember { mutableStateOf(Api.prefs.getBoolean("downloadsTab", false)) }
    Column(Modifier.fillMaxSize()) {
        if (signedIn) {
            val labels = listOf(if (Tv.on) "This TV" else "This phone", if (Api.me?.optBoolean("owner") == true) "Everyone’s, on every device" else "On all my devices")
            TabRow(if (all) 1 else 0) {
                labels.forEachIndexed { i, t -> Tab((i == 1) == all, { all = i == 1; Api.prefs.edit().putBoolean("downloadsTab", all).apply() }, Modifier.focusRing(), text = { Text(t) }) }
            }
        }
        Box(Modifier.weight(1f)) { if (all && signedIn) WhoHasPage() else DownloadsPage() }
    }
}

/** A change waiting for a yes. */
private class Asking(val what: String, val pick: JSONObject, val question: String, val button: String)

private val appNames = mapOf("android" to "Android app", "mac" to "Mac app", "web" to "Browser")
private val statuses = listOf("" to "Any status", "done" to "Downloaded", "downloading" to "Downloading", "failed" to "Failed", "removing" to "Waiting for the device", "removed" to "Removed")

private fun plural(n: Int, one: String) = "$n $one" + if (n == 1) "" else "s"
private fun ago(t: Long): String {
    if (t <= 0) return "never"
    val s = maxOf(0L, System.currentTimeMillis() / 1000 - t)
    return when {
        s < 90 -> "just now"
        s < 3600 -> "${Math.round(s / 60.0)} minutes ago"
        s < 86400 * 2 -> plural(Math.round(s / 3600.0).toInt(), "hour") + " ago"
        else -> plural(Math.round(s / 86400.0).toInt(), "day") + " ago"
    }
}
private fun line(vararg parts: String) = parts.filter { it.isNotEmpty() }.joinToString(" · ")

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun WhoHasPage() {
    val context = LocalContext.current; val scope = rememberCoroutineScope()
    var d by remember { mutableStateOf<JSONObject?>(null) }
    var problem by remember { mutableStateOf("") }
    var said by remember { mutableStateOf("") }
    var q by remember { mutableStateOf("") }
    var person by remember { mutableStateOf("") }
    var device by remember { mutableStateOf("") }
    var status by remember { mutableStateOf("") }
    var withRemoved by remember { mutableStateOf(false) }
    var asking by remember { mutableStateOf<Asking?>(null) }
    var turn by remember { mutableStateOf(0) }
    val size = { n: Long -> if (n > 0) bytes(context, n) else "" }
    suspend fun load() {
        val my = ++turn
        val p = listOf("q" to q.trim(), "person" to person, "device" to device, "status" to status, "removed" to if (withRemoved) "1" else "").filter { it.second.isNotEmpty() }
        runCatching { Api.get("offline", *p.toTypedArray()) }
            .onSuccess { if (my == turn) { d = it; problem = "" } }
            .onFailure { if (my == turn) problem = it.message ?: "Couldn’t load the downloads." }
    }
    fun act(what: String, pick: JSONObject) = scope.launch {
        runCatching { Api.post("offline/$what", pick) }
            .onSuccess { said = it.s("message").ifEmpty { "Done." }; problem = "" }
            .onFailure { said = ""; problem = it.message ?: "That didn’t work." }
        load()
    }
    LaunchedEffect(q, person, device, status, withRemoved) { if (q.isNotEmpty()) delay(300); load() }
    LaunchedEffect(Unit) { while (true) { delay(60_000); load() } }

    val x = d
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        if (said.isNotEmpty()) item { Dim(said) }
        if (problem.isNotEmpty()) item { Text(problem, color = MaterialTheme.colorScheme.error) }
        if (x == null) { if (problem.isEmpty()) item { Box(Modifier.fillMaxWidth().padding(24.dp), Alignment.Center) { CircularProgressIndicator() } }; return@LazyColumn }
        if (x.has("connected") && !x.optBoolean("connected")) {
            item { Dim("Keeping track of downloads needs BackTrackarr. " + if (Api.me?.optBoolean("owner") == true) "Connect it under Connections." else "The owner hasn’t connected it yet.") }
            return@LazyColumn
        }
        val ev = x.optBoolean("everyone"); val canStop = x.optBoolean("can_stop")
        val t = x.optJSONObject("total") ?: JSONObject()
        val files = t.optInt("files"); val total = t.optLong("bytes")
        val people = x.list("people"); val devices = x.list("devices"); val items = x.list("items")
        val count = { n: Int, b: Long -> plural(n, "download") + if (b > 0) ", " + bytes(context, b) else "" }

        item {
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(12.dp), Arrangement.spacedBy(8.dp)) {
                    if (files > 0) {
                        Text(line(plural(files, "download"), size(total), if (ev) plural(t.optInt("people"), "person").replace("persons", "people") else "", plural(t.optInt("devices"), "device")), fontWeight = FontWeight.Medium)
                        if (t.optInt("removing") > 0) Dim("${t.optInt("removing")} waiting to be removed")
                        Button({ asking = Asking("remove", obj("all" to true), "Remove ALL of ${if (ev) "everyone’s" else "your"} downloads, on every device? ${count(files, total)}. Each device deletes its files the next time it checks in. Nothing is removed from Plex.", "Remove everything") },
                            Modifier.focusRing(), colors = ButtonDefaults.buttonColors(MaterialTheme.colorScheme.error, MaterialTheme.colorScheme.onError)) { Text(if (ev) "Remove everything, everywhere" else "Remove all my downloads") }
                    } else Dim(if (ev) "Nobody has downloaded anything yet." else "You haven’t downloaded anything in the apps yet.")
                }
            }
        }
        item {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                OutlinedTextField(q, { q = it }, Modifier.fillMaxWidth(), label = { Text("Search titles, people, devices") }, singleLine = true)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (ev) Choice("Person", listOf("" to "Everyone") + people.map { it.s("id") to it.s("name") }, person, show = true) { person = it }
                    Choice("Device", listOf("" to "Every device") + devices.map { it.s("id") to it.s("name") + if (ev && it.s("person").isNotEmpty()) " (${it.s("person")})" else "" }, device, show = true) { device = it }
                    Choice("Status", statuses, status, show = true) { status = it }
                }
                Row(verticalAlignment = Alignment.CenterVertically) { Switch(withRemoved, { withRemoved = it }, Modifier.focusRing().named("Show removed too")); Spacer(Modifier.width(8.dp)); Text("Show removed too") }
            }
        }
        if (ev && people.isNotEmpty()) {
            item { Text("People", style = MaterialTheme.typography.titleMedium) }
            items(people, key = { "p" + it.s("id") }) { g ->
                val id = g.s("id"); val name = g.s("name"); val owner = g.optBoolean("owner"); val off = g.has("allowed") && !g.optBoolean("allowed")
                Card(Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(12.dp), Arrangement.spacedBy(4.dp)) {
                        Text(name + if (owner) " (owner)" else "", fontWeight = FontWeight.Medium)
                        Dim(line(plural(g.optInt("files"), "download"), size(g.optLong("bytes")), plural(g.optInt("devices"), "device"), if (g.optInt("removing") > 0) "${g.optInt("removing")} waiting to be removed" else "", if (off) "downloads turned off" else ""))
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            OutlinedButton({ person = if (person == id) "" else id; device = "" }, Modifier.focusRing()) { Text(if (person == id) "Show everyone" else "Show only theirs") }
                            OutlinedButton({ asking = Asking("remove", obj("person" to id), "Remove everything $name has downloaded, on all their devices? ${count(g.optInt("files"), g.optLong("bytes"))}. Each device deletes its files the next time it checks in. Nothing is removed from Plex.", "Remove all of theirs") }, Modifier.focusRing()) { Text("Remove all of theirs") }
                            if (canStop && !owner) {
                                if (off) OutlinedButton({ act("stop", obj("person" to id, "stop" to false)) }, Modifier.focusRing()) { Text("Let them download again") }
                                else OutlinedButton({ asking = Asking("stop", obj("person" to id, "stop" to true), "Stop $name downloading? They can still watch. What they have already stays until you remove it.", "Stop them downloading") }, Modifier.focusRing()) { Text("Stop them downloading") }
                            }
                        }
                    }
                }
            }
        }
        if (devices.isNotEmpty()) {
            item { Text("Devices", style = MaterialTheme.typography.titleMedium) }
            items(devices, key = { "d" + it.s("id") }) { g ->
                val id = g.s("id"); val name = g.s("name")
                Card(Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(12.dp), Arrangement.spacedBy(4.dp)) {
                        Text(name, fontWeight = FontWeight.Medium)
                        Dim(line(if (ev) g.s("person") else "", appNames[g.s("app")] ?: g.s("app"), plural(g.optInt("files"), "download"), size(g.optLong("bytes")), "last checked in " + ago(g.optLong("last_seen"))))
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            OutlinedButton({ device = if (device == id) "" else id; person = "" }, Modifier.focusRing()) { Text(if (device == id) "Show every device" else "Show only this device") }
                            OutlinedButton({ asking = Asking("remove", obj("device" to id), "Remove everything on $name? ${count(g.optInt("files"), g.optLong("bytes"))}. It deletes its files the next time it checks in. Nothing is removed from Plex.", "Remove everything on it") }, Modifier.focusRing()) { Text("Remove everything on it") }
                        }
                    }
                }
            }
        }
        val narrowed = q.isNotEmpty() || person.isNotEmpty() || device.isNotEmpty() || status.isNotEmpty()
        item { Text("Downloads" + if (narrowed) " (${items.size} shown)" else "", style = MaterialTheme.typography.titleMedium) }
        if (items.isEmpty()) item { Dim(if (narrowed) "Nothing matches." else "Nothing here.") }
        items(items, key = { "i" + it.optLong("id") }) { it ->
            val st = it.s("status"); val removing = it.optBoolean("removing"); val dev = it.s("device_name"); val title = it.s("title").ifEmpty { "A title" }
            val (label, color) = when {
                st == "removed" -> "Removed" to MaterialTheme.colorScheme.onSurfaceVariant
                removing -> "Waiting for the device" to Color(0xFFE0A030)
                st == "done" -> (if (it.s("app") == "web") "Saved" else "Downloaded") to Color(0xFF3FB950)
                st == "failed" -> "Failed" to MaterialTheme.colorScheme.error
                else -> "Downloading" to MaterialTheme.colorScheme.onSurfaceVariant
            }
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(12.dp), Arrangement.spacedBy(4.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(title, Modifier.weight(1f), fontWeight = FontWeight.Medium)
                        Text(label, color = color, style = MaterialTheme.typography.labelLarge)
                    }
                    Dim(line(if (ev) it.s("name") else "", dev, if (it.optBoolean("converted")) "Smaller copy" else "Original", size(it.optLong("size")), if (st == "removed") "removed " + ago(it.optLong("updated")) else "started " + ago(it.optLong("started"))))
                    if (removing) Dim((if (it.s("app") == "web") "A browser saved this file on their computer. They’ll be asked to delete it when they next open Frontarr there. " else "It’s deleted the next time $dev checks in. ") +
                        "Last checked in " + ago(it.optLong("last_seen")) + (it.s("remove_by").takeIf { b -> b.isNotEmpty() }?.let { b -> " · asked by $b" } ?: "") + ".")
                    if (st != "removed") {
                        if (removing) OutlinedButton({ act("keep", obj("id" to it.optLong("id"))) }, Modifier.focusRing()) { Text("Keep it after all") }
                        else OutlinedButton({ asking = Asking("remove", obj("id" to it.optLong("id")), "Remove “$title” from $dev${if (ev) " (${it.s("name")})" else ""}? The file is deleted there the next time it checks in. It stays in Plex.", "Remove") }, Modifier.focusRing()) { Text("Remove") }
                    }
                }
            }
        }
        item { Dim("Titles in hidden libraries never show here. A device hears about a removal when Frontarr is next opened on it, and every 15 minutes while it’s open.", Modifier.padding(top = 8.dp)) }
    }
    asking?.let { a ->
        AlertDialog({ asking = null }, { TextButton({ asking = null; act(a.what, a.pick) }, Modifier.focusRing()) { Text(a.button, color = MaterialTheme.colorScheme.error) } },
            dismissButton = { TextButton({ asking = null }, Modifier.focusRing()) { Text("Cancel") } }, text = { Text(a.question) })
    }
}
