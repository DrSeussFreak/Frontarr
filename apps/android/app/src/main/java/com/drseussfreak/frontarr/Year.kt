package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.json.JSONObject

// A year in review for this person, from Frontarr's copy of the play history.
// The owner can pick anyone.

private val monthNames = listOf("J", "F", "M", "A", "M", "J", "J", "A", "S", "O", "N", "D")
private val dayNames = listOf("S", "M", "T", "W", "T", "F", "S")

@Composable
fun YearPage() {
    var year by rememberSaveable { mutableStateOf("") }
    var who by rememberSaveable { mutableStateOf("") }
    val nav = LocalNav.current
    Loading("$year/$who", { Api.get("year", "year" to year, "who" to who) }) { d ->
        fun ints(k: String) = d.optJSONArray(k)?.let { a -> (0 until a.length()).map { a.optInt(it) } } ?: listOf()
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 24.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            item { Text("${d.optInt("year")} in review" + if (who.isNotEmpty()) ": " + d.s("name") else "", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold) }
            item {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Choice("Year", ints("years").map { "$it" to "$it" }, "${d.optInt("year")}", show = true) { year = it }
                    val people = d.list("people")
                    if (people.size > 1) Choice("Person", people.map { it.s("id") to it.s("name") }, d.s("who"), show = true) { who = it }
                }
            }
            if (d.optInt("plays") == 0) { item { Text("Nothing played in ${d.optInt("year")} yet.") }; return@LazyColumn }
            item {
                @OptIn(ExperimentalLayoutApi::class)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf(Triple("plays", "play", "plays"), Triple("hours", "hour", "hours"), Triple("movies", "film", "films"), Triple("episodes", "episode", "episodes"), Triple("tracks", "song", "songs"), Triple("days", "day with something on", "days with something on")).filter { it.first != "tracks" || d.optInt("tracks") > 0 }.forEach { (k, one, more) ->
                        Surface(shape = MaterialTheme.shapes.medium, tonalElevation = 2.dp) { Column(Modifier.padding(12.dp)) { Text("%,d".format(d.optInt(k)), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold); Dim(if (d.optInt(k) == 1) one else more) } }
                    }
                }
            }
            if (d.s("busiest").isNotEmpty()) item {
                val day = runCatching { java.time.LocalDate.parse(d.s("busiest")).format(java.time.format.DateTimeFormatter.ofPattern("EEEE d MMMM")) }.getOrDefault(d.s("busiest"))
                Text(d.optInt("busiestPlays").let { if (it == 1) "Busiest day: $day, with 1 play." else "Busiest day: $day, with $it plays." })
            }
            if (d.optInt("untimed") > 0) item { Dim(d.optInt("untimed").let { if (it == 1) "Hours leave out 1 play of a title no longer in your libraries." else "Hours leave out $it plays of titles no longer in your libraries." }) }
            item { Head("By month"); Bars(ints("months"), monthNames) }
            item { Head("By day of the week"); Bars(ints("weekdays"), dayNames) }
            for ((k, t) in listOf("topMovies" to "Top films", "topShows" to "Top shows", "topArtists" to "Top artists")) {
                val l = d.list(k)
                if (l.isNotEmpty()) item {
                    Head(t, Modifier.padding(top = 8.dp))
                    l.forEachIndexed { i, x -> Text("${i + 1}. " + x.s("title") + " · " + x.optInt("plays") + if (x.optInt("plays") == 1) " play" else " plays", Modifier.padding(vertical = 3.dp).then(if (x.s("key").isNotEmpty()) Modifier.clickable { nav.open(Title(x.s("key"), x.s("title"))) }.focusRing() else Modifier)) }
                }
            }
        }
    }
}

@Composable
private fun Bars(v: List<Int>, names: List<String>) {
    val top = maxOf(1, v.maxOrNull() ?: 1)
    Row(Modifier.fillMaxWidth().height(130.dp).padding(top = 6.dp), Arrangement.spacedBy(4.dp), Alignment.Bottom) {
        v.forEachIndexed { i, n ->
            Column(Modifier.weight(1f).fillMaxHeight().semantics { contentDescription = "${names[i]}: " + count(n, "play") }, verticalArrangement = Arrangement.Bottom, horizontalAlignment = Alignment.CenterHorizontally) {
                Box(Modifier.fillMaxWidth().fillMaxHeight(maxOf(0.02f, n.toFloat() / top) * 0.85f).background(MaterialTheme.colorScheme.primary, RoundedCornerShape(topStart = 4.dp, topEnd = 4.dp)))
                Dim(names[i])
            }
        }
    }
}
