package com.drseussfreak.frontarr

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale

// Plex's libraries as a whole, for the owner: look for new files in all of
// them, add one, change folders, delete one. The same page as on the web.

private val kinds = listOf("movie" to "Films", "show" to "TV", "artist" to "Music", "photo" to "Photos", "video" to "Other videos")
private val languages = listOf("en-US" to "English (US)", "en-GB" to "English (UK)", "en-AU" to "English (Australia)", "en-CA" to "English (Canada)", "de-DE" to "German", "fr-FR" to "French", "fr-CA" to "French (Canada)", "es-ES" to "Spanish", "es-MX" to "Spanish (Mexico)", "it-IT" to "Italian", "nl-NL" to "Dutch", "pt-BR" to "Portuguese (Brazil)", "pt-PT" to "Portuguese", "sv-SE" to "Swedish", "da-DK" to "Danish", "nb-NO" to "Norwegian", "fi-FI" to "Finnish", "pl-PL" to "Polish", "cs-CZ" to "Czech", "hu-HU" to "Hungarian", "ru-RU" to "Russian", "tr-TR" to "Turkish", "ja-JP" to "Japanese", "ko-KR" to "Korean", "zh-CN" to "Chinese")
private fun clean(l: List<String>) = l.map { it.trim() }.filter { it.isNotEmpty() }

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LibrariesPage() {
    var libs by remember { mutableStateOf<List<JSONObject>?>(null) }; var problem by remember { mutableStateOf("") }; var said by remember { mutableStateOf("") }
    var adding by remember { mutableStateOf(false) }; var managing by remember { mutableStateOf<JSONObject?>(null) }; var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(Api.changes, again) {
        while (true) {
            try { libs = Api.getAll("libraries").objects(); problem = "" } catch (e: java.io.IOException) { problem = e.message ?: "Plex didn’t answer." }
            delay(if (libs?.any { it.optBoolean("busy") } == true) 3000 else 20000)
        }
    }
    LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        item {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button({ Api.run({ said = "Plex is looking for new files in every library. New titles show up here when it’s done."; again++ }) { Api.post("libraries/scan") } }, Modifier.focusRing()) { Text("Scan all libraries") }
                OutlinedButton({ Api.refreshing = true }, Modifier.focusRing()) { Text("Choose libraries…") }
                OutlinedButton({ adding = true }, Modifier.focusRing()) { Text("Add a library…") }
            }
            if (said.isNotEmpty()) Dim(said)
            if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
        }
        if (libs == null && problem.isEmpty()) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        items(libs.orEmpty(), key = { it.s("id") }) { l ->
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(l.s("title"), fontWeight = FontWeight.SemiBold)
                    Dim(kinds.firstOrNull { it.first == l.s("kind") }?.second ?: l.s("kind"))
                    if (l.optBoolean("busy")) Dim(l.s("doing").ifEmpty { "Working…" } + if (l.optInt("progress") > 0) " ${l.optInt("progress")}%" else "")
                    Dim(l.strings("folders").joinToString(" · ").ifEmpty { "No folders" })
                }
                OutlinedButton({ managing = l }, Modifier.focusRing().semantics { contentDescription = "Manage " + l.s("title") }) { Text("Manage") }
            }
        }
    }
    managing?.let { ManageLibrary(it.s("id"), it.s("title")) { managing = null; again++ } }
    if (adding) AddLibrary { adding = false; again++ }
}

/** A library's folders, one line each, the way the computer running Plex sees them. */
@Composable
private fun FolderList(folders: List<String>, set: (List<String>) -> Unit) {
    var browsing by remember { mutableStateOf(false) }
    folders.forEachIndexed { i, f ->
        Row(verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(f, { v -> set(folders.toMutableList().also { it[i] = v }) }, Modifier.weight(1f), label = { Text("Folder") }, placeholder = { Text("/data/movies") }, singleLine = true)
            TextButton({ set(folders.toMutableList().also { it.removeAt(i) }.ifEmpty { listOf("") }) }, Modifier.focusRing().semantics { contentDescription = "Remove folder ${i + 1}" }) { Text("Remove") }
        }
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        OutlinedButton({ browsing = true }, Modifier.focusRing()) { Text("Browse Plex’s folders…") }
        TextButton({ set(folders + "") }, Modifier.focusRing()) { Text("Add a folder") }
    }
    Dim("Choose each folder from Plex, or type it the way the computer running Plex sees it, like /data/movies, or D:\\Movies on Windows.")
    if (browsing) FolderBrowser({ browsing = false }) { p -> val i = folders.indexOfFirst { it.isBlank() }; set(if (i < 0) folders + p else folders.toMutableList().also { it[i] = p }) }
}

/** Walks the folders the computer running Plex can see and hands back the one chosen. It only reads. */
@Composable
private fun FolderBrowser(close: () -> Unit, use: (String) -> Unit) = Sheet("Plex’s folders", close) {
    var path by remember { mutableStateOf("") }; var d by remember { mutableStateOf<JSONObject?>(null) }; var problem by remember { mutableStateOf("") }
    LaunchedEffect(path) { problem = ""; try { d = Api.get("libraries/browse", "path" to path) } catch (e: java.io.IOException) { problem = e.message ?: "Plex didn’t answer." } }
    val here = d?.s("path").orEmpty()
    Head(if (d == null) "Asking Plex…" else here.ifEmpty { "Drives and starting places" })
    Row(Modifier.padding(vertical = 8.dp), Arrangement.spacedBy(8.dp)) {
        OutlinedButton({ path = d?.s("up").orEmpty() }, Modifier.focusRing(), enabled = here.isNotEmpty()) { Text("Up one folder") }
        Button({ use(here); close() }, Modifier.focusRing(), enabled = here.isNotEmpty()) { Text("Use this folder") }
    }
    if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
    LazyColumn {
        val l = d?.list("folders").orEmpty()
        if (d != null && l.isEmpty()) item { Dim("No folders in here.") }
        items(l, key = { it.s("path") }) { f -> Text("📁  " + f.s("title"), Modifier.fillMaxWidth().focusRing().clickable(onClickLabel = "Open") { path = f.s("path") }.padding(vertical = 14.dp, horizontal = 6.dp).semantics { contentDescription = "Folder " + f.s("title") }) }
    }
}

@Composable
private fun AddLibrary(close: () -> Unit) {
    var name by remember { mutableStateOf("") }; var kind by remember { mutableStateOf("movie") }; var folders by remember { mutableStateOf(listOf("")) }; var busy by remember { mutableStateOf(false) }
    var lang by remember { mutableStateOf(Locale.getDefault().toLanguageTag().let { t -> if (languages.any { it.first == t }) t else "en-US" }) }
    Sheet("Add a library", close, "Add library" to {
        busy = true
        Api.run { try { Api.post("libraries", "name" to name, "kind" to kind, "language" to lang, "folders" to JSONArray(clean(folders))); Api.notice = "“${name.trim()}” was added to Plex. It shows in the menu once Plex has looked through it."; close() } finally { busy = false } }
    }, name.isNotBlank() && clean(folders).isNotEmpty() && !busy) {
        Column(Modifier.verticalScroll(rememberScrollState()).widthIn(max = 720.dp), Arrangement.spacedBy(10.dp)) {
            OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), label = { Text("Name, like Kids films") }, singleLine = true)
            Choice("Kind", kinds, kind, show = true) { kind = it }
            if (kind != "photo" && kind != "video") Choice("Language for titles", languages, lang, show = true) { lang = it }
            Head("Folders"); FolderList(folders) { folders = it }
        }
    }
}

/** The folders and the delete button of one library, inside Manage library. */
@Composable
fun LibraryFolders(id: String, title: String, start: List<String>, saved: () -> Unit, close: () -> Unit) {
    var folders by remember { mutableStateOf(start.ifEmpty { listOf("") }) }; var kept by remember { mutableStateOf(start) }; var said by remember { mutableStateOf("") }
    var deleting by remember { mutableStateOf(false) }; var typed by remember { mutableStateOf("") }
    Head("Folders"); Dim("Plex looks for titles in these folders.")
    FolderList(folders) { folders = it }
    OutlinedButton({ Api.run({ kept = clean(folders); said = "Folders saved. Plex looks through them now."; saved() }) { Api.post("library/$id", "do" to "folders", "folders" to JSONArray(clean(folders))) } }, Modifier.focusRing(), enabled = clean(folders).isNotEmpty() && clean(folders) != kept) { Text("Save folders") }
    if (said.isNotEmpty()) Dim(said)
    Head("Delete library"); Dim("Plex forgets everything in “$title”: titles, watch history, ratings and collections. Your files stay on disk.")
    OutlinedButton({ typed = ""; deleting = true }, Modifier.focusRing()) { Text("Delete library…", color = MaterialTheme.colorScheme.error) }
    if (deleting) AlertDialog({ deleting = false },
        { TextButton({ deleting = false; Api.run({ Api.notice = "“$title” was deleted from Plex."; close(); Api.changes++ }) { Api.delete("library/$id", "confirm" to typed); reload() } }, Modifier.focusRing(), enabled = typed.trim() == title.trim()) { Text("Delete library", color = if (typed.trim() == title.trim()) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant) } },
        dismissButton = { TextButton({ deleting = false }, Modifier.focusRing()) { Text("Cancel") } },
        title = { Text("Delete “$title”?") },
        text = { Column(verticalArrangement = Arrangement.spacedBy(10.dp)) { Text("Plex forgets everything in this library: titles, watch history, ratings and collections. This can’t be undone. Your files stay on disk."); Text("To go ahead, type the library’s name: $title"); OutlinedTextField(typed, { typed = it }, singleLine = true, label = { Text("Library name") }) } })
}
