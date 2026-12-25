package com.drseussfreak.frontarr

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject

// Webhooks, for the owner: what Frontarr tells others, and the address others
// use to tell Frontarr. The same page as on the web.

private val hookKinds = listOf("backtrackarr" to "A Discord channel, picked from a list", "discord" to "Discord, with a pasted webhook address", "ntfy" to "ntfy", "json" to "Home Assistant or anything else")

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun HooksPage() {
    var again by remember { mutableIntStateOf(0) }; var editing by remember { mutableStateOf<JSONObject?>(null) }; var asking by remember { mutableStateOf("") }
    val context = LocalContext.current
    fun turn(on: Boolean) = Api.run({ again++ }) { Api.post("hooks/address", "on" to on) }
    Loading(again, { Api.get("hooks") }) { d ->
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), Arrangement.spacedBy(10.dp)) {
            Head("Frontarr tells others"); Dim("Playing events come from Frontarr’s own apps. Watched and rated also come from other Plex apps, within about two minutes.")
            d.list("hooks").forEach { x ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) { Text(x.s("name") + if (x.optBoolean("on")) "" else " (off)", fontWeight = FontWeight.SemiBold); if (x.optBoolean("gone")) Text(x.s("host") + " · needs a new channel", color = MaterialTheme.colorScheme.error) else Dim(x.s("host")) }
                    OutlinedButton({ editing = x }, Modifier.focusRing().semantics { contentDescription = "Change " + x.s("name") }) { Text("Change") }
                }
            }
            OutlinedButton({ editing = JSONObject() }, Modifier.focusRing()) { Text("Add a webhook…") }
            Head("Others tell Frontarr", Modifier.padding(top = 10.dp)); Dim("New titles then appear in about a minute, instead of with the next copy.")
            if (d.s("address").isEmpty()) Button({ turn(true) }, Modifier.focusRing()) { Text("Turn on") }
            else {
                val address = Api.server + d.s("address")
                Text("Paste this address into Plex (Settings, Webhooks; needs Plex Pass), and into Sonarr and Radarr (Settings, Connect, Webhook). Anyone who has it can make Frontarr look for changes, so keep it private.")
                SelectionContainer { Text(address, fontWeight = FontWeight.Medium) }
                Dim("This is the address this device uses for Frontarr. If those apps reach Frontarr another way, put their address for it in front.")
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton({ context.getSystemService(ClipboardManager::class.java)?.setPrimaryClip(ClipData.newPlainText("Webhook address", address)); Api.notice = "Copied." }, Modifier.focusRing()) { Text("Copy") }
                    OutlinedButton({ asking = "new" }, Modifier.focusRing()) { Text("Make a new address") }
                    OutlinedButton({ asking = "off" }, Modifier.focusRing()) { Text("Turn off") }
                }
            }
            listOf("sent" to "Sent lately", "came" to "Received lately").forEach { (k, t) ->
                Head(t, Modifier.padding(top = 10.dp)); val l = d.list(k)
                if (l.isEmpty()) Dim("Nothing yet.")
                l.forEach { n -> Column(Modifier.semantics(true) {}) { Dim(stamp(n.optLong("at")) + " · " + n.s("name")); Text(n.s("what"), color = if (n.optBoolean("ok")) Color.Unspecified else MaterialTheme.colorScheme.error) } }
            }
        }
        editing?.let { x -> HookForm(x, d) { editing = null; again++ } }
    }
    if (asking.isNotEmpty()) AlertDialog({ asking = "" }, { TextButton({ val on = asking == "new"; asking = ""; turn(on) }, Modifier.focusRing()) { Text(if (asking == "new") "Make a new address" else "Turn off") } }, dismissButton = { TextButton({ asking = "" }, Modifier.focusRing()) { Text("Cancel") } },
        title = { Text(if (asking == "new") "Make a new address?" else "Turn it off?") }, text = { Text(if (asking == "new") "The old one stops working." else "The address stops working.") })
}

/** Every Discord channel, under its Discord category and in Discord's order: value to name, by heading. */
private fun channelGroups(c: JSONObject): List<Pair<String, List<Pair<String, String>>>> {
    val out = linkedMapOf<String, MutableList<Pair<String, String>>>(); val used = mutableSetOf<String>(); val servers = c.list("discord")
    servers.forEach { sv -> sv.list("channels").forEach { ch ->
        val label = (if (servers.size > 1) sv.s("name") + " · " else "") + ch.s("category").ifEmpty { "No category" }; val id = ch.s("channel")
        if (id.isNotEmpty()) used += id
        out.getOrPut(label) { mutableListOf() } += if (id.isNotEmpty()) "c:$id" to "#" + ch.s("name") else "d:" + ch.s("discord_id") to "#" + ch.s("name") + " (added when you save)"
    } }
    val other = c.list("channels").filter { it.s("id") !in used }.map { "c:" + it.s("id") to it.s("name") }
    return (if (other.isEmpty()) listOf() else listOf((if (out.isEmpty()) "Ready to use" else "Other channels") to other)) + out.toList()
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun HookForm(x: JSONObject, d: JSONObject, close: () -> Unit) {
    val id = x.s("id"); val host = x.s("host"); val gone = x.optBoolean("gone")
    var name by remember { mutableStateOf(x.s("name")) }; var kind by remember { mutableStateOf(x.s("kind").ifEmpty { "backtrackarr" }) }
    var url by remember { mutableStateOf("") }; var secret by remember { mutableStateOf("") }; var on by remember { mutableStateOf(x.optBoolean("on", true)) }
    var picked by remember { mutableStateOf(if (id.isEmpty()) setOf("added", "watched", "offline", "online") else x.strings("events").toSet()) }
    var channels by remember { mutableStateOf<JSONObject?>(null) }; var channel by remember { mutableStateOf(if (gone || x.s("channel").isEmpty()) "" else "c:" + x.s("channel")) }
    var problem by remember { mutableStateOf("") }; var said by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }; var removing by remember { mutableStateOf(false) }
    val groups = remember(channels) { channels?.let(::channelGroups).orEmpty() }; val known = groups.flatMap { it.second }.toMap()
    LaunchedEffect(kind) { if (kind == "backtrackarr" && channels == null) channels = try { Api.get("hooks/channels") } catch (e: java.io.IOException) { obj("paired" to true, "problem" to (e.message ?: "BackTrackarr didn’t answer.")) } }
    fun go(done: () -> Unit, f: suspend () -> Unit) { busy = true; problem = ""; said = ""; Api.run { try { f(); done() } catch (e: java.io.IOException) { problem = e.message ?: "That didn’t work." } finally { busy = false } } }
    val bt = kind == "backtrackarr"
    Sheet(if (id.isEmpty()) "Add a webhook" else x.s("name"), close, "Save" to {
        if (bt && channel !in known) problem = "Choose a Discord channel."
        else go(close) {
            // One BackTrackarr doesn't post to yet is added there first.
            val ch = if (!bt) "" else if (channel.startsWith("c:")) channel.drop(2) else Api.post("hooks/channels", "discord_id" to channel.drop(2)).s("id")
            Api.post("hooks", "id" to id, "name" to name, "kind" to kind, "url" to if (bt) "" else url.trim(), "secret" to if (bt) "" else secret, "channel" to ch, "on" to on, "events" to JSONArray(picked.toList()))
        }
    }, name.isNotBlank() && !busy) {
        Column(Modifier.verticalScroll(rememberScrollState()).widthIn(max = 720.dp), Arrangement.spacedBy(10.dp)) {
            if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
            if (said.isNotEmpty()) Dim(said)
            OutlinedTextField(name, { name = it.take(60) }, Modifier.fillMaxWidth(), label = { Text("Name, such as Family Discord") }, singleLine = true)
            Choice("Send to", hookKinds, kind, show = true) { kind = it }
            val c = channels
            if (!bt) {
                OutlinedTextField(url, { url = it }, Modifier.fillMaxWidth(), label = { Text(if (id.isEmpty()) "Address (https://…)" else "Address saved ($host)") }, singleLine = true)
                OutlinedTextField(secret, { secret = it }, Modifier.fillMaxWidth(), label = { Text(if (x.optBoolean("signed")) "Secret saved" else "Secret, if you want messages signed (optional)") }, singleLine = true, visualTransformation = PasswordVisualTransformation())
            } else if (c == null) Dim("Reading the channels from BackTrackarr…")
            else if (!c.optBoolean("paired")) Dim("Connect BackTrackarr first: it is the one that talks to Discord. Open Connections, connect BackTrackarr, then come back here. Or choose another kind under “Send to”.")
            else if (groups.isEmpty()) Dim(c.s("problem").ifEmpty { "BackTrackarr has no Discord channels yet. Open BackTrackarr, go to its Notifications page, and add a Discord bot or a channel there. Then come back here." })
            else {
                var open by remember { mutableStateOf(false) }
                Box {
                    OutlinedButton({ open = true }, Modifier.focusRing()) { Text("Discord channel: " + (known[channel] ?: if (gone) "choose a new one" else "choose one")) }
                    DropdownMenu(open, { open = false }) { groups.forEach { (t, l) -> Head(t, Modifier.padding(horizontal = 12.dp, vertical = 6.dp)); l.forEach { (k, n) -> DropdownMenuItem({ Text(if (k == channel) "✓ $n" else n) }, { open = false; channel = k }) } } }
                }
                if (gone) Text("BackTrackarr no longer has the channel this used ($host). Choose a new one and save.", color = MaterialTheme.colorScheme.error)
                if (c.s("problem").isNotEmpty()) Dim(c.s("problem")) else if (!c.optBoolean("bot")) Dim("To see every channel in your Discord server here, add a Discord bot on BackTrackarr’s Notifications page.")
            }
            Row(verticalAlignment = Alignment.CenterVertically) { Text("On", Modifier.weight(1f)); Switch(on, { on = it }, Modifier.focusRing().semantics { contentDescription = "On" }) }
            Head("Send when")
            val events = d.optJSONArray("events") ?: JSONArray()
            (0 until events.length()).mapNotNull { events.optJSONArray(it) }.forEach { e ->
                val k = e.optString(0); val yes = k in picked
                Row(Modifier.fillMaxWidth().focusRing().clickable { picked = if (yes) picked - k else picked + k }, verticalAlignment = Alignment.CenterVertically) { Checkbox(yes, null, Modifier.padding(10.dp)); Text(e.optString(1)) }
            }
            if (id.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton({ go({ said = "It arrived at $host." }) { Api.post("hooks/$id/test") } }, Modifier.focusRing(), enabled = !busy) { Text("Send a test") }
                OutlinedButton({ removing = true }, Modifier.focusRing(), enabled = !busy) { Text("Remove", color = MaterialTheme.colorScheme.error) }
            }
        }
    }
    if (removing) AlertDialog({ removing = false }, { TextButton({ removing = false; go(close) { Api.delete("hooks/$id") } }, Modifier.focusRing()) { Text("Remove") } }, dismissButton = { TextButton({ removing = false }, Modifier.focusRing()) { Text("Cancel") } }, title = { Text("Remove “${x.s("name")}”?") })
}
