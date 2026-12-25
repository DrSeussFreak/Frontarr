package com.drseussfreak.frontarr

import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject

/**
 * Edit a title on Plex, as Plex's own "Edit" does (the owner only): details,
 * tags and people, posters, backgrounds and logos, fixing the match, and the
 * files (refresh, analyse, delete one). What is saved is locked, so Plex keeps it.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun EditTitle(key: String, title: String, close: () -> Unit) {
    var info by remember { mutableStateOf<JSONObject?>(null) }
    var part by remember { mutableStateOf("words") }
    val scope = rememberCoroutineScope()
    val reload: () -> Unit = { scope.launch { Api.attempt { info = Api.get("meta/$key") } } }
    LaunchedEffect(key) { reload() }
    Dialog({ Api.changes++; close() }, DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(Modifier.fillMaxSize()) {
            Column(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing).padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("Edit “$title”", Modifier.weight(1f), style = MaterialTheme.typography.titleLarge, maxLines = 2)
                    TextButton({ Api.changes++; close() }, Modifier.focusRing()) { Text("Done") }
                }
                val i = info ?: return@Column Box(Modifier.fillMaxSize(), Alignment.Center) { CircularProgressIndicator() }
                val kinds = i.strings("pictures").ifEmpty { listOf("poster") }
                val parts = listOfNotNull("words" to "Details", if (i.list("tags").isNotEmpty()) "tags" to "Tags & people" else null, "poster" to "Poster", if ("art" in kinds) "art" to "Background" else null,
                    if ("logo" in kinds) "logo" to "Logo" else null, if (i.optBoolean("canMatch")) "match" to "Fix match" else null, "tools" to "Files & tools")
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { parts.forEach { (id, t) -> FilterChip(part == id, { part = id }, { Text(t) }, Modifier.focusRing()) } }
                Box(Modifier.weight(1f)) {
                    when (part) {
                        "tags" -> TagsPart(key, i, reload)
                        "poster", "art", "logo" -> PicturesPart(key, part)
                        "match" -> MatchPart(key, i, close)
                        "tools" -> ToolsPart(key, i, reload)
                        else -> WordsPart(key, i, reload)
                    }
                }
            }
        }
    }
}

@Composable
private fun Locked(on: Boolean, unlock: () -> Unit) {
    if (!on) return
    Text("Locked", Modifier.border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(6.dp)).padding(6.dp, 1.dp), style = MaterialTheme.typography.labelSmall)
    TextButton(unlock, Modifier.focusRing()) { Text("Unlock") }
}

@Composable
private fun WordsPart(key: String, info: JSONObject, saved: () -> Unit) {
    val fields = info.list("fields")
    val values = remember(info) { mutableStateMapOf<String, String>().apply { fields.forEach { put(it.s("id"), it.s("value")) } } }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Dim("What you change here is locked, so Plex keeps it when it refreshes. Unlock a field to let Plex fill it in again.")
        fields.forEach { f ->
            val id = f.s("id")
            Row(verticalAlignment = Alignment.CenterVertically) { Text(f.s("label"), style = MaterialTheme.typography.titleSmall); Spacer(Modifier.width(8.dp)); Locked(f.optBoolean("locked")) { Api.run(saved) { Api.post("meta/$key", "unlock" to id) } } }
            OutlinedTextField(values[id] ?: "", { values[id] = it }, Modifier.fillMaxWidth(), minLines = if (f.optBoolean("long")) 4 else 1,
                placeholder = { if (id == "originallyAvailableAt") Text("Like 1994-06-24") })
        }
        Button({
            val changed = JSONObject().apply { fields.forEach { f -> val v = values[f.s("id")] ?: ""; if (v != f.s("value")) put(f.s("id"), v) } }
            if (changed.length() == 0) Api.notice = "Nothing was changed." else Api.run({ Api.notice = "Saved to Plex."; saved() }) { Api.post("meta/$key", "values" to changed) }
        }, Modifier.focusRing()) { Text("Save") }
        Spacer(Modifier.height(24.dp))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TagsPart(key: String, info: JSONObject, saved: () -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        Dim("Saving a list locks it, so Plex keeps it when it refreshes. Unlock to let Plex fill it in again.")
        info.list("tags").forEach { l ->
            val id = l.s("id"); val roles = l.optBoolean("roles")
            val have = remember(l.toString()) { mutableStateListOf<Pair<String, String>>().apply { l.list("tags").forEach { add(it.s("tag") to it.s("role")) } } }
            var name by remember(l.toString()) { mutableStateOf("") }; var role by remember(l.toString()) { mutableStateOf("") }
            val add = { val v = name.trim(); if (v.isNotEmpty() && have.none { it.first.equals(v, true) }) have.add(v to role.trim()); name = ""; role = "" }
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) { Head(l.s("label")); Spacer(Modifier.width(8.dp)); Locked(l.optBoolean("locked")) { Api.run(saved) { Api.post("meta/$key/tags", "field" to id, "unlock" to true) } } }
                if (have.isEmpty()) Dim("None")
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    have.toList().forEach { t -> InputChip(true, { have.remove(t) }, { Text(t.first + if (t.second.isNotEmpty()) " as ${t.second}" else "") }, Modifier.focusRing().semantics { contentDescription = "Take away ${t.first}" }, trailingIcon = { Text("×") }) }
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    OutlinedTextField(name, { name = it }, Modifier.widthIn(max = 260.dp), singleLine = true, placeholder = { Text(if (roles) "Add a name" else "Add") })
                    if (roles) OutlinedTextField(role, { role = it }, Modifier.widthIn(max = 220.dp), singleLine = true, placeholder = { Text("Part played") })
                    OutlinedButton(add, Modifier.focusRing()) { Text("Add") }
                    Button({ add(); val arr = JSONArray(have.map { obj("tag" to it.first, "role" to it.second) }); Api.run({ Api.notice = "${l.s("label")} saved to Plex."; saved() }) { Api.post("meta/$key/tags", "field" to id, "tags" to arr) } }, Modifier.focusRing()) { Text("Save ${l.s("label").lowercase()}") }
                }
            }
        }
        Spacer(Modifier.height(24.dp))
    }
}

@Composable
private fun PicturesPart(key: String, kind: String) {
    val context = LocalContext.current; val scope = rememberCoroutineScope()
    var list by remember(kind) { mutableStateOf<List<JSONObject>?>(null) }
    var link by remember { mutableStateOf("") }
    val name = mapOf("art" to "background", "logo" to "logo")[kind] ?: "poster"
    val load: () -> Unit = { scope.launch { list = null; Api.attempt { list = Api.getAll("meta/$key/pictures", "kind" to kind).objects() }; if (list == null) list = listOf() } }
    LaunchedEffect(kind) { load() }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { u: Uri? ->
        u ?: return@rememberLauncherForActivityResult
        scope.launch {
            Api.attempt {
                val type = context.contentResolver.getType(u) ?: "image/jpeg"
                val bytes = withContext(Dispatchers.IO) { context.contentResolver.openInputStream(u)?.use { it.readBytes() } } ?: throw Failure("That file couldn’t be read.")
                if (bytes.size > 15 shl 20) throw Failure("That picture is too large. The limit is 15 MB.")
                Lock.beforeRisk()
                withContext(Dispatchers.IO) {
                    Api.http.newCall(Request.Builder().url(Api.url("/api/meta/$key/upload?kind=$kind")).post(bytes.toRequestBody(type.toMediaType())).build()).execute().use { r ->
                        if (r.code != 200) throw Failure(runCatching { JSONObject(r.body!!.string()).getString("error") }.getOrDefault("Uploading didn’t work."))
                    }
                }
                Api.notice = "Uploaded. Plex uses it now."
            }
            load()
        }
    }
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) { OutlinedButton({ pick.launch("image/*") }, Modifier.focusRing()) { Text("Upload from this phone") }; Dim("Up to 15 MB") }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(link, { link = it }, Modifier.weight(1f), singleLine = true, placeholder = { Text("https://… a picture’s web address") })
            OutlinedButton({ val l = link.trim(); if (l.isNotEmpty()) Api.run({ link = ""; Api.notice = "Plex fetched it and uses it now."; load() }) { Api.post("meta/$key/link?kind=$kind", "url" to l) } }, Modifier.focusRing()) { Text("Use link") }
        }
        val l = list
        if (l == null) CircularProgressIndicator()
        else if (l.isEmpty()) Dim("Plex has no other ${name}s for this title. Upload one, or paste a link.")
        else LazyVerticalGrid(GridCells.Adaptive(if (kind == "poster") 110.dp else 180.dp), Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            items(l, key = { it.s("url") }) { p ->
                val on = p.optBoolean("selected")
                Column(Modifier.focusRing().clickable(enabled = !on) { Api.run({ Api.notice = "The new $name is in use."; load() }) { Api.post("meta/$key/pictures?kind=$kind", "url" to p.s("url")) } }
                    .semantics { contentDescription = if (on) "In use: ${p.s("provider")}" else "Use this $name: ${p.s("provider")}" }) {
                    coil.compose.AsyncImage(Api.url(p.s("src")), null, Modifier.fillMaxWidth().aspectRatio(if (kind == "poster") 2f / 3 else 16f / 9).then(if (on) Modifier.border(3.dp, MaterialTheme.colorScheme.primary, RoundedCornerShape(6.dp)) else Modifier), contentScale = ContentScale.Fit)
                    Dim(if (on) "In use" else p.s("provider"), lines = 1)
                }
            }
        }
    }
}

@Composable
private fun MatchPart(key: String, info: JSONObject, close: () -> Unit) {
    var title by remember { mutableStateOf(info.s("title")) }
    var year by remember { mutableStateOf(info.optInt("year").takeIf { it > 0 }?.toString() ?: "") }
    var list by remember { mutableStateOf<List<JSONObject>?>(null) }
    var unmatching by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val search: () -> Unit = { scope.launch { list = null; Api.attempt { list = Api.getAll("meta/$key/matches", "title" to title, "year" to year).objects() }; if (list == null) list = listOf() } }
    LaunchedEffect(Unit) { search() }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Dim(if (info.optBoolean("matched")) "Wrong title, poster or description? Search for the right one and choose it." else "This title isn’t matched yet. Search for it and choose the right one.")
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(title, { title = it }, Modifier.weight(1f), singleLine = true, label = { Text("Title") })
            OutlinedTextField(year, { year = it.filter(Char::isDigit).take(4) }, Modifier.width(90.dp), singleLine = true, label = { Text("Year") })
            Button(search, Modifier.focusRing()) { Text("Search") }
        }
        val l = list
        if (l == null) CircularProgressIndicator() else if (l.isEmpty()) Text("Nothing found. Try a shorter title, or no year.")
        l?.forEach { m ->
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                coil.compose.AsyncImage(Api.url(m.s("src")), null, Modifier.width(56.dp).aspectRatio(2f / 3), contentScale = ContentScale.Crop)
                Column(Modifier.weight(1f)) { Text(m.s("name") + if (m.optInt("year") > 0) " (${m.optInt("year")})" else "", style = MaterialTheme.typography.titleSmall); Dim("Score ${m.optInt("score")}"); if (m.s("summary").isNotEmpty()) Dim(m.s("summary"), lines = 3) }
                OutlinedButton({ Api.run({ Api.notice = "Matched. Plex is getting the new details."; Api.changes++; close() }) { Api.post("meta/$key/match", "guid" to m.s("guid"), "name" to m.s("name"), "year" to m.optInt("year")) } }, Modifier.focusRing()) { Text("Choose") }
            }
        }
        if (info.optBoolean("matched")) OutlinedButton({ unmatching = true }, Modifier.focusRing()) { Text("Unmatch…") }
        Spacer(Modifier.height(24.dp))
    }
    if (unmatching) AlertDialog({ unmatching = false }, { TextButton({ unmatching = false; Api.run({ Api.changes++; close() }) { Api.post("meta/$key/unmatch") } }, Modifier.focusRing()) { Text("Unmatch") } },
        dismissButton = { TextButton({ unmatching = false }, Modifier.focusRing()) { Text("Keep it") } },
        text = { Text("Unmatch “${info.s("title")}”? Plex forgets its details, poster and description until you match it again. Your files aren’t touched.") })
}

@Composable
private fun ToolsPart(key: String, info: JSONObject, saved: () -> Unit) {
    val context = LocalContext.current
    var deleting by remember { mutableStateOf<JSONObject?>(null) }
    var typed by remember { mutableStateOf("") }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        OutlinedButton({ Api.run({ Api.notice = "Plex is fetching its details again." }) { Api.post("refresh/$key") } }, Modifier.focusRing()) { Text("Refresh details") }
        Dim("Plex fetches this title’s details and pictures again (locked fields stay).")
        OutlinedButton({ Api.run({ Api.notice = "Plex is analysing the files." }) { Api.post("meta/$key/analyze") } }, Modifier.focusRing()) { Text("Analyse") }
        Dim("Plex looks at the files again: length, picture and sound.")
        val files = info.list("files")
        if (files.isNotEmpty()) Head("Files")
        files.forEach { f ->
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(f.s("name").ifEmpty { "File" })
                    Dim(listOf(f.s("resolution").let { if (it.all(Char::isDigit) && it.isNotEmpty()) it + "p" else it }, f.s("container").uppercase(), if (f.optLong("size") > 0) bytes(context, f.optLong("size")) else "").filter { it.isNotEmpty() }.joinToString(" · "))
                }
                OutlinedButton({ typed = ""; deleting = f }, Modifier.focusRing()) { Text("Delete file…", color = MaterialTheme.colorScheme.error) }
            }
        }
    }
    deleting?.let { f ->
        AlertDialog({ deleting = null }, { TextButton({ deleting = null; Api.run({ Api.notice = "Deleted."; saved() }) { Api.post("meta/$key/deletefile", "media" to f.optLong("id")) } }, Modifier.focusRing(), enabled = typed == "DELETE") { Text("Delete", color = MaterialTheme.colorScheme.error) } },
            dismissButton = { TextButton({ deleting = null }, Modifier.focusRing()) { Text("Keep it") } },
            title = { Text("Delete ${f.s("name").ifEmpty { "this file" }} from the disk?") },
            text = { Column(verticalArrangement = Arrangement.spacedBy(8.dp)) { Text("This can’t be undone. Plex can only do it when “Allow media deletion” is on in its settings. Type DELETE to go ahead."); OutlinedTextField(typed, { typed = it }, singleLine = true) } })
    }
}
