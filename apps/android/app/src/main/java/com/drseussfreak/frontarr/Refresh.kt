package com.drseussfreak.frontarr

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import org.json.JSONArray

/** Scan Plex libraries: tick one or more (remembered on this device), then Plex looks for new files in each. */
@Composable
fun RefreshLibraries(close: () -> Unit) {
    var libs by remember { mutableStateOf<List<Triple<String, String, String>>?>(null) } // id, title, what Plex is doing
    var picked by remember { mutableStateOf(setOf<String>()) }
    var full by remember { mutableStateOf(false) }
    var asking by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        Api.run {
            val a = Api.getAll("libraries")
            val l = (0 until a.length()).map { a.getJSONObject(it) }.map { Triple(it.s("id"), it.s("title"), if (it.optBoolean("busy")) it.s("doing").ifEmpty { "working…" } else "") }
            val had = Api.prefs.getString("refreshPicks", "").orEmpty().split(",").filter { it.isNotEmpty() }
            picked = if (had.isEmpty()) l.map { it.first }.toSet() else had.filter { id -> l.any { it.first == id } }.toSet()
            libs = l
        }
    }
    val l = libs.orEmpty()
    val chosen = l.map { it.first }.filter { it in picked }
    val names = l.filter { it.first in picked }.joinToString(", ") { it.second }
    val label = when (chosen.size) { 0 -> "Refresh"; l.size -> "Refresh all ${l.size}"; 1 -> "Refresh 1 library"; else -> "Refresh ${chosen.size} libraries" }
    fun go() {
        busy = true
        Api.run({ busy = false }) {
            try {
                Api.post("libraries/scan", "ids" to JSONArray(chosen), "full" to full)
                Api.prefs.edit().putString("refreshPicks", chosen.joinToString(",")).apply()
                Api.notice = (if (full) "Plex is refreshing " else "Plex is looking for new files in ") + names + ". New titles show up when it’s done."
                close()
            } finally { busy = false }
        }
    }
    if (asking) AlertDialog({ asking = false }, { TextButton({ asking = false; go() }, Modifier.focusRing()) { Text("Refresh") } }, dismissButton = { TextButton({ asking = false }) { Text("Cancel") } },
        text = { Text("Download posters, descriptions and ratings again for $names? This can take hours for a large library.") })
    else AlertDialog(close,
        confirmButton = { Button({ if (full) asking = true else go() }, Modifier.focusRing(), enabled = chosen.isNotEmpty() && !busy) { Text(label) } },
        dismissButton = { TextButton(close, Modifier.focusRing()) { Text("Close") } },
        title = { Text("Scan Plex libraries") },
        text = {
            if (libs == null) CircularProgressIndicator()
            else Column(Modifier.verticalScroll(rememberScrollState())) {
                Text("Plex looks through its folders for new, moved and removed files. To only read what Plex already has, use “Refresh Frontarr”.", style = MaterialTheme.typography.bodySmall)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton({ picked = l.map { it.first }.toSet() }, Modifier.focusRing()) { Text("All") }
                    OutlinedButton({ picked = emptySet() }, Modifier.focusRing()) { Text("None") }
                }
                l.forEach { (id, title, doing) ->
                    Row(Modifier.fillMaxWidth().focusRing().clickable { picked = if (id in picked) picked - id else picked + id }, verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(id in picked, { on -> picked = if (on) picked + id else picked - id }, Modifier.named(title))
                        Text(if (doing.isEmpty()) title else "$title · $doing")
                    }
                }
                Row(Modifier.fillMaxWidth().focusRing().clickable { full = !full }, verticalAlignment = Alignment.CenterVertically) {
                    Checkbox(full, { full = it }, Modifier.named("Also download posters and details again"))
                    Column {
                        Text("Also download posters and details again")
                        Text("Slow: can take hours. Leave it off to only find new, moved or removed files.", style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        })
}
