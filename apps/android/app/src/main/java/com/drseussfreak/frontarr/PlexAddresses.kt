package com.drseussfreak.frontarr

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import kotlinx.coroutines.launch
import org.json.JSONObject

private val modes = listOf("auto" to "Automatic", "home" to "Home only", "away" to "Away only")
private fun JSONObject.now() = if (optBoolean("works")) "Using the ${s("using")} address." else "Plex doesn’t answer right now."

/** Plex's address at home and away; the server uses whichever answers. Shown as text with Change, so a stray tap changes nothing. */
@Composable
fun PlexAddresses(pad: Modifier) {
    var d by remember { mutableStateOf<JSONObject?>(null) }; var changing by remember { mutableStateOf(false) }; var back by remember { mutableStateOf(false) }
    LaunchedEffect(Api.changes) { runCatching { d = Api.get("addresses") } }
    val l = d ?: return
    val before = l.optJSONObject("before")?.takeIf { it.s("home").isNotEmpty() || it.s("away").isNotEmpty() }
    Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp)) {
        Head("Plex addresses", pad)
        Dim(l.now() + " Frontarr uses home when it can, and away when it can’t.")
        listOf("home" to "Home", "away" to "Away").forEach { (k, name) ->
            Column { Text(name + if (l.optBoolean("works") && l.s("using") == k) " · in use" else "", fontWeight = FontWeight.Bold); Dim(l.s(k).ifEmpty { "Not set" }) }
        }
        Column { Text("Use", fontWeight = FontWeight.Bold); Dim(modes.toMap()[l.s("mode")] ?: "Automatic") }
        Row(Modifier, Arrangement.spacedBy(8.dp)) {
            OutlinedButton({ changing = true }, Modifier.focusRing()) { Text("Change") }
            if (before != null) TextButton({ back = true }, Modifier.focusRing()) { Text("Put back") }
        }
    }
    if (changing) PlexAddressEditor(l, { changing = false }) { d = it }
    if (back && before != null) AlertDialog({ back = false }, {
        TextButton({ back = false; Api.run { d = Api.post("addresses", "home" to before.s("home"), "away" to before.s("away"), "mode" to before.s("mode").ifEmpty { "auto" }).also { Api.notice = "Put back. " + it.now() } } }) { Text("Put back") }
    }, dismissButton = { TextButton({ back = false }) { Text("Cancel") } }, title = { Text("Put back the addresses from before the last change?") },
        text = { Text("Home: ${before.s("home").ifEmpty { "not set" }}\nAway: ${before.s("away").ifEmpty { "not set" }}") })
}

/** Nothing changes until Save, which first tries each address and says next to it what's wrong. */
@Composable
private fun PlexAddressEditor(from: JSONObject, close: () -> Unit, saved: (JSONObject) -> Unit) {
    var home by remember { mutableStateOf(from.s("home")) }; var away by remember { mutableStateOf(from.s("away")) }; var mode by remember { mutableStateOf(from.s("mode").ifEmpty { "auto" }) }
    var tried by remember { mutableStateOf<JSONObject?>(null) }; var problem by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    fun go(f: suspend () -> Unit) { busy = true; problem = ""; scope.launch { try { f() } catch (e: java.io.IOException) { problem = e.message ?: "That didn’t work." } finally { busy = false } } }
    suspend fun store() { val n = Api.post("addresses", "home" to home, "away" to away, "mode" to mode); saved(n); Api.notice = "Saved. " + n.now(); close() }
    suspend fun test() {
        if (home.isBlank() && away.isBlank()) { problem = "Give at least one address."; return }
        val r = Api.post("addresses/test", "home" to home, "away" to away); val h = r.getJSONObject("home"); val a = r.getJSONObject("away")
        h.s("address").let { if (it.isNotEmpty()) home = it }; a.s("address").let { if (it.isNotEmpty()) away = it }
        tried = r
        if (h.optBoolean("ok") && a.optBoolean("ok")) store() else problem = "Not saved yet: one address doesn’t work from the server."
    }
    Dialog({ if (!busy) close() }) {
        Surface(Modifier.border(1.dp, MaterialTheme.colorScheme.outlineVariant, MaterialTheme.shapes.large), shape = MaterialTheme.shapes.large) {
            Column(Modifier.verticalScroll(rememberScrollState()).padding(20.dp), Arrangement.spacedBy(10.dp)) {
                Head("Plex addresses")
                AddressBox("Home address", home, "192.168.1.20 or http://192.168.1.20:32400", tried?.optJSONObject("home"), !busy) { home = it; tried = null; problem = "" }
                AddressBox("Away address", away, "plex.example.com or https://plex.example.com", tried?.optJSONObject("away"), !busy) { away = it; tried = null; problem = "" }
                Choice("Use", modes, mode, show = true) { mode = it }
                if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
                Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp, Alignment.End), Alignment.CenterVertically) {
                    TextButton(close, Modifier.focusRing(), enabled = !busy) { Text("Cancel") }
                    if (tried != null && !busy) TextButton({ go { store() } }, Modifier.focusRing()) { Text("Save anyway") }
                    Button({ go { test() } }, Modifier.focusRing(), enabled = !busy) { Text(if (busy) "Trying…" else "Save") }
                }
            }
        }
    }
}

@Composable
internal fun AddressBox(name: String, v: String, eg: String, r: JSONObject?, on: Boolean, set: (String) -> Unit) = OutlinedTextField(v, set, Modifier.fillMaxWidth(), enabled = on, label = { Text(name) }, singleLine = true,
    isError = r != null && !r.optBoolean("ok"), supportingText = { Text(r?.s("why")?.ifEmpty { null } ?: "For example $eg") })
