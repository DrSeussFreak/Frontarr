package com.drseussfreak.frontarr

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

/** Suggestions BackTrackarr made for whoever is signed in, as the web app's For you page shows them. */
@Composable
fun ForYouPage() {
    var kind by remember { mutableStateOf("movie") }
    var asking by remember { mutableStateOf("") }
    if (asking.isNotEmpty()) AskDialog("title", asking, "") { asking = "" }
    Loading(kind, { Api.get("backtrackarr/recs", "kind" to kind) }) { d ->
        val items = d.list("items"); val have = items.filter { it.s("key").isNotEmpty() }; val other = items.filter { it.s("key").isEmpty() }
        val added = remember(kind) { mutableStateListOf<String>() }
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            item {
                Column(Modifier.padding(16.dp, 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Dim("Suggestions from BackTrackarr" + (d.s("user").let { if (it.isEmpty()) "" else " for " + Api.person(it) }) + ".")
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        listOf("movie" to "Movies", "show" to "Shows").forEach { (k, t) -> FilterChip(k == kind, { kind = k }, { Text(t) }, Modifier.focusRing()) }
                    }
                }
            }
            if (items.isEmpty()) item { Empty("BackTrackarr has no suggestions here yet.") }
            if (have.isNotEmpty()) item { Shelf("Already in Plex", have.map { Card(it.s("key"), kind, it.s("title"), it.optInt("year"), it.s("thumb")) }) }
            if (other.isNotEmpty()) item { Head("Not in Plex yet", Modifier.padding(16.dp, 6.dp)) }
            items(other, key = { it.s("id") }) { x ->
                Column(Modifier.fillMaxWidth().padding(16.dp, 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(x.s("title") + if (x.optInt("year") > 0) " (${x.optInt("year")})" else "", fontWeight = FontWeight.Bold, style = MaterialTheme.typography.titleSmall)
                    val facts = listOf(x.optDouble("tmdb_rating", 0.0).let { if (it > 0) "★ %.1f".format(it) else "" }, x.s("rt"), x.strings("providers").joinToString()).filter { it.isNotEmpty() }
                    if (facts.isNotEmpty()) Dim(facts.joinToString(" · "))
                    if (x.s("reason").isNotEmpty()) Dim(x.s("reason"))
                    if (x.s("overview").isNotEmpty()) Text(x.s("overview"), style = MaterialTheme.typography.bodyMedium, maxLines = 4)
                    val id = x.s("id")
                    when {
                        x.s("added_to").isNotEmpty() -> Dim("Asked for in " + x.s("added_to"))
                        id in added -> Dim("Added")
                        !d.optBoolean("can_add") && Center.requests -> OutlinedButton({ asking = x.s("title") + if (x.optInt("year") > 0) " (${x.optInt("year")})" else "" }, Modifier.focusRing()) { Text("Ask for this") }
                        d.optBoolean("can_add") -> OutlinedButton({ Api.run { val r = Api.post("backtrackarr/recs/$id/add"); Api.notice = r.s("message").ifEmpty { "Added." }; added += id } }, Modifier.focusRing()) { Text(if (kind == "movie") "Add to Radarr" else "Add to Sonarr") }
                    }
                }
            }
        }
    }
}
