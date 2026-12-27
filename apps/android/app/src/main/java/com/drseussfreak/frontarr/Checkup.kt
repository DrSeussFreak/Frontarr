package com.drseussfreak.frontarr

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.json.JSONObject

// Things worth fixing in the owner's libraries, worked out by the server from
// Frontarr's copy: the same page as on the web.

private val kinds = listOf("duplicates" to "Duplicates", "missing" to "Missing episodes", "quality" to "Low quality", "subtitles" to "No subtitles")
private val about = mapOf(
    "duplicates" to "Films you have more than once, in one library or several, and titles with more than one file.",
    "missing" to "Gaps between the episodes you have. Specials aren’t counted, and episodes after the last one you have can’t be seen here.",
    "quality" to "Films and episodes smaller than 720p, the worst first.",
    "subtitles" to "Films and shows with no subtitles at all, not even in another language.")
private val what = mapOf("duplicates" to ("title kept twice" to "titles kept twice"), "missing" to ("show with gaps" to "shows with gaps"), "quality" to ("low-quality title" to "low-quality titles"), "subtitles" to ("title without subtitles" to "titles without subtitles"))

@Composable
fun CheckupPage() {
    var kind by rememberSaveable { mutableStateOf("duplicates") }
    var lib by rememberSaveable { mutableStateOf("") }
    val nav = LocalNav.current
    Column(Modifier.fillMaxSize().padding(horizontal = 16.dp)) {
        Row(Modifier.horizontalScroll(rememberScrollState()).padding(top = 12.dp), Arrangement.spacedBy(8.dp)) {
            kinds.forEach { (k, t) -> if (k == kind) Button({}, Modifier.focusRing()) { Text(t) } else OutlinedButton({ kind = k }, Modifier.focusRing()) { Text(t) } }
        }
        Dim(about[kind] ?: "", Modifier.padding(vertical = 8.dp))
        // Another tab or app starts empty, never with the last one's titles.
        key(kind) { Loading(kind + "/" + lib, { Api.get("checkup", "kind" to kind, "section" to lib) }) { d ->
            val libs = d.list("libraries").filter { kind != "missing" || it.s("type") == "show" }
            val rows = d.list("rows"); val total = d.optInt("total"); val w = what[kind]!!
            LazyColumn(contentPadding = PaddingValues(bottom = 24.dp)) {
                item { Choice("Library", listOf("" to "All libraries") + libs.map { it.s("id") to it.s("title") }, lib, show = true) { lib = it } }
                if (kind == "subtitles" && d.optInt("unknown") > 0) item { val u = d.optInt("unknown"); Dim("$u ${if (u == 1) "title isn’t" else "titles aren’t"} checked yet. Frontarr learns about subtitles once the Plex copy has read each title in full.", Modifier.padding(vertical = 6.dp)) }
                item { Text(if (total == 0) "Nothing found. All good here." else "$total ${if (total == 1) w.first else w.second}" + if (total > rows.size) ", the first ${rows.size} shown" else "", Modifier.padding(vertical = 8.dp), fontWeight = FontWeight.Medium) }
                rows.groupBy { it.s("library") }.forEach { (name, l) ->
                    item { Head(name, Modifier.padding(top = 14.dp, bottom = 4.dp)) }
                    items(l) { r -> Row(r) { k -> nav.open(Title(k, r.s("title"))) } }
                }
            }
        } }
    }
}

@Composable
private fun Row(r: JSONObject, open: (String) -> Unit) {
    Column(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
        Text(r.s("title") + if (r.optInt("year") > 0) " (${r.optInt("year")})" else "", Modifier.clickable { open(r.s("key")) }.focusRing(), fontWeight = FontWeight.Medium)
        Dim(r.s("note"))
        r.list("copies").forEach { c -> Text(c.s("library") + " · " + c.s("note"), Modifier.padding(start = 14.dp, top = 4.dp).clickable { open(c.s("key")) }.focusRing(), style = MaterialTheme.typography.bodyMedium) }
        HorizontalDivider(Modifier.padding(top = 6.dp))
    }
}
