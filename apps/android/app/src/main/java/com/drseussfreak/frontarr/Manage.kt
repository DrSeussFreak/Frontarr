package com.drseussfreak.frontarr

import androidx.compose.ui.semantics.stateDescription
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.background
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

private class Job(val id: String, val title: String, val about: String, val ask: String = "")

/** Plex's own library: look for new files, refresh it, tidy it up and change its settings. */
@Composable
fun ManageLibrary(id: String, title: String, close: () -> Unit) {
    var d by remember { mutableStateOf<JSONObject?>(null) }; var problem by remember { mutableStateOf("") }; var beat by remember { mutableIntStateOf(0) }
    var name by remember { mutableStateOf(title) }; var ask by remember { mutableStateOf<Job?>(null) }; var said by remember { mutableStateOf("") }
    LaunchedEffect(Unit) { try { d = Api.get("library/$id").also { name = it.s("title") } } catch (e: java.io.IOException) { problem = e.message ?: "Plex didn’t answer." } }
    LaunchedEffect(beat, d?.optBoolean("busy")) {
        while (d != null && (beat > 0 || d?.optBoolean("busy") == true)) {
            delay(2500)
            val l = runCatching { Api.get("library/$id", "brief" to "1") }.getOrNull() ?: continue
            d = l.put("settings", d?.optJSONArray("settings"))
            if (!l.optBoolean("busy")) break
        }
    }
    fun act(what: String, done: String, value: String = "", setting: String = "") = Api.run({ said = done; beat++ }) { Api.post("library/$id", "do" to what, "value" to value, "id" to setting) }
    val jobs = listOf(
        Job("scan", "Scan for new files", "Finds titles you added, moved or removed."),
        Job("refresh", "Refresh all metadata", "Downloads posters, descriptions and ratings again. This can take hours.", "Plex downloads everything in this library again, which can take hours."),
        Job("analyze", "Analyze files", "Reads picture and sound details of each file again."),
        Job("trash", "Empty trash", "Forgets titles whose files are gone. Your files aren’t touched.", "Titles whose files are missing are removed from Plex, with their watch history. If a drive is disconnected, connect it first."))
    fun start(j: Job) { act(j.id, if (j.id == "trash") "Trash emptied." else "Plex has started.") }
    Sheet("Manage $title", close) {
        Column(Modifier.verticalScroll(rememberScrollState()).widthIn(max = 720.dp), Arrangement.spacedBy(10.dp)) {
            if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
            val l = d ?: return@Column
            if (l.optBoolean("busy")) {
                val p = l.optInt("progress")
                Text(l.s("doing").ifEmpty { "Working…" } + if (p > 0) " $p%" else "")
                if (p > 0) LinearProgressIndicator({ p / 100f }, Modifier.fillMaxWidth()) else LinearProgressIndicator(Modifier.fillMaxWidth())
                OutlinedButton({ act("stop", "Stopped.") }, Modifier.focusRing()) { Text("Stop") }
            } else Dim(said.ifEmpty { l.optLong("scanned").let { if (it > 0) "Last looked for new files " + DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT).format(Date(it * 1000)) else "Nothing is running." } })
            Head("Keep up to date")
            jobs.forEach { j -> Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { Column(Modifier.weight(1f)) { Text(j.title); Dim(j.about) }; OutlinedButton({ if (j.ask.isEmpty()) start(j) else ask = j }, Modifier.focusRing().semantics { contentDescription = j.title }) { Text("Start") } } }
            Head("Name")
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { OutlinedTextField(name, { name = it }, Modifier.weight(1f), label = { Text("Library name") }, singleLine = true); OutlinedButton({ act("rename", "Renamed in Plex. The menu follows in a moment.", name) }, Modifier.focusRing(), enabled = name.isNotBlank() && name != l.s("title")) { Text("Save") } }
            val settings = l.list("settings")
            if (settings.isNotEmpty()) Head("Settings in Plex")
            settings.forEach { s -> key(s.s("id")) { Setting(s) { v -> act("set", "Saved in Plex.", v, s.s("id")) } } }
            LibraryFolders(id, l.s("title"), l.strings("folders"), { beat++ }, close)
        }
    }
    ask?.let { j -> AlertDialog({ ask = null }, { TextButton({ ask = null; start(j) }) { Text("Start") } }, dismissButton = { TextButton({ ask = null }) { Text("Cancel") } }, title = { Text(j.title + "?") }, text = { Text(j.ask) }) }
}

@Composable
private fun Setting(s: JSONObject, save: (String) -> Unit) {
    var v by remember { mutableStateOf(s.s("value")) }; val label = s.s("label")
    fun set(n: String) { v = n; s.put("value", n); save(n) }
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) { Text(label); if (s.s("summary").isNotEmpty()) Dim(s.s("summary")) }
        when (s.s("kind")) {
            "bool" -> Switch(v == "1", { set(if (it) "1" else "0") }, Modifier.focusRing().semantics { contentDescription = label })
            "choice" -> Choice(label, s.list("options").map { it.s("value") to it.s("title") }, v, show = true) { set(it) }
            else -> { OutlinedTextField(v, { v = it }, Modifier.width(180.dp), label = { Text(label) }, singleLine = true); OutlinedButton({ set(v) }, Modifier.focusRing()) { Text("Save") } }
        }
    }
}

/** Each theme drawn in its own colours; picking one changes the app at once. Closed, it shows only the one in use. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ThemePicker(now: String) = Column {
    var open by rememberSaveable { mutableStateOf(false) }
    val dark = androidx.compose.foundation.isSystemInDarkTheme(); val t = themeInUse(dark)
    val used = if (OwnThemes.usingLight(dark)) Api.settings.s("themeLight").ifEmpty { "paper" } else now
    OutlinedButton({ open = !open }, Modifier.focusRing().semantics { stateDescription = if (open) "Open" else "Closed" }) {
        Box(Modifier.size(12.dp).background(Color(t.accent), CircleShape)); Spacer(Modifier.width(8.dp)); Text("Theme: ${t.name}  " + if (open) "▴" else "▾")
    }
    if (open) OwnThemes.all().takeIf { it.isNotEmpty() }?.let { own ->
        Dim("Yours")
        FlowRow(Modifier.padding(vertical = 6.dp), Arrangement.spacedBy(8.dp), Arrangement.spacedBy(4.dp)) { own.forEach { (id, x) -> key(id) { ThemeButton(id, x, id == used, dark) } } }
    }
    if (open) listOf("Dark", "True black", "Light").forEach { g ->
        Dim(g)
        FlowRow(Modifier.padding(vertical = 6.dp), Arrangement.spacedBy(8.dp), Arrangement.spacedBy(4.dp)) { themes.forEach { (id, x) -> if (x.group == g) key(id) { ThemeButton(id, x, id == used, dark) } } }
    }
}

@Composable
private fun ThemeButton(id: String, t: Theme, on: Boolean, dark: Boolean) =
    OutlinedButton({ OwnThemes.use(id, dark) }, Modifier.focusRing().semantics { selected = on },
        colors = ButtonDefaults.outlinedButtonColors(containerColor = Color(t.bg), contentColor = Color(t.text)),
        border = BorderStroke(if (on) 2.dp else 1.dp, Color(t.accent).copy(alpha = if (on) 1f else 0.35f))) {
        Box(Modifier.size(12.dp).background(Color(t.accent), CircleShape)); Spacer(Modifier.width(8.dp)); Text(if (on) "${t.name} ✓" else t.name)
    }
