package com.drseussfreak.frontarr

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.json.JSONObject

// Select mode on a library's page, in Search and in a list: ticks on the posters and a bar at the bottom
// that adds all the ticked titles to a list or, for the owner, edits them together. The rules are in
// Choosing.kt. What is ticked stays ticked when it is scrolled away. Not on a TV.

class Picking {
    var on by mutableStateOf(false); private set
    var chosen by mutableStateOf(Choosing()); private set
    var busy by mutableStateOf(false); private set
    /** Counts up when the ticks are thrown away, so an answer that comes late isn't added to new ones. */
    private var turn = 0
    fun start() { on = true }
    fun stop() { on = false; clear() }
    fun clear() { turn++; chosen = Choosing(); busy = false }
    fun tap(c: Card) { chosen = chosen.tap(Chosen(c.key, c.type)) }
    /** Ticks the whole list, loaded or not. */
    fun everything(whole: Whole<Card>) {
        val mine = turn; busy = true
        if (whole.count > Choosing.MOST) Api.notice = "That’s the most at once: %,d titles.".format(Choosing.MOST)
        Api.run {
            try { val got = whole.some(0, minOf(whole.count, Choosing.MOST)) { Chosen(it.key, it.type) }; if (mine == turn && on) chosen = chosen.set(got, true) } finally { if (mine == turn) busy = false }
        }
    }
}

/** Starts and ends selecting. A TV has no such button. */
@Composable
fun SelectButton(pick: Picking, whole: Whole<Card>) {
    if (!Tv.on) OutlinedButton({ if (pick.on) pick.stop() else pick.start() }, Modifier.focusRing(), enabled = pick.on || whole.count > 0) { Text(if (pick.on) "Done selecting" else "Select") }
}

/** A poster that takes a tick instead of opening its title. */
@Composable
fun PickPoster(c: Card, pick: Picking) {
    val ticked = pick.chosen.has(c.key); val main = MaterialTheme.colorScheme.primary
    Column(Modifier.focusRing().toggleable(ticked, enabled = !pick.busy, role = Role.Checkbox) { pick.tap(c) }.padding(4.dp).semantics(mergeDescendants = true) { contentDescription = c.spoken }) {
        PosterFace(c) {
            if (ticked) Box(Modifier.matchParentSize().border(3.dp, main, MaterialTheme.shapes.medium))
            Box(Modifier.align(Alignment.TopStart).padding(6.dp).size(26.dp).clip(CircleShape).background(if (ticked) main else Color(0x99000000)).border(2.dp, Color.White, CircleShape), Alignment.Center) {
                if (ticked) Text("✓", Modifier.clearAndSetSemantics { }, MaterialTheme.colorScheme.onPrimary, fontWeight = FontWeight.Bold)
            }
        }
    }
}

/** What can be done with the ticked titles. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PickBar(pick: Picking, whole: Whole<Card>) {
    var adding by remember { mutableStateOf<List<Chosen>?>(null) }; var editing by remember { mutableStateOf<Choosing.Editable.Yes?>(null) }
    BackHandler { pick.stop() }
    fun some() = (pick.chosen.count > 0).also { if (!it) Api.notice = "Tick some titles first." }
    Surface(tonalElevation = 3.dp) {
        Column(Modifier.fillMaxWidth().padding(12.dp, 6.dp).semantics { contentDescription = Tr.of("Chosen titles") }) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("${pick.chosen.count} chosen", Modifier.weight(1f), fontWeight = FontWeight.Bold, maxLines = 1)
                if (pick.busy) CircularProgressIndicator(Modifier.padding(end = 8.dp).size(20.dp))
                TextButton({ pick.everything(whole) }, Modifier.focusRing(), enabled = !pick.busy && whole.count > 0) { Text("Select all") }
                TextButton({ pick.clear() }, Modifier.focusRing()) { Text("Clear") }
                TextButton({ pick.stop() }, Modifier.focusRing()) { Text("Done") }
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button({ if (some()) adding = pick.chosen.all }, Modifier.focusRing(), enabled = !pick.busy) { Text("Add to list…") }
                if (Api.me?.optBoolean("owner") == true) OutlinedButton({
                    if (some()) when (val e = pick.chosen.editable) {
                        is Choosing.Editable.Yes -> editing = e
                        Choosing.Editable.Mixed -> Api.notice = "Choose titles of one kind (all films, all shows…) from your own server."
                        Choosing.Editable.TooMany -> Api.notice = "Choose between 1 and 500 titles."
                    }
                }, Modifier.focusRing(), enabled = !pick.busy) { Text("Edit together…") }
            }
        }
    }
    adding?.let { AddToList(it) { adding = null } }
    editing?.let { EditTogether(it) { editing = null } }
}

/** Several titles of one kind at once: some details, and tags added or taken away (the owner only). */
@Composable
private fun EditTogether(e: Choosing.Editable.Yes, close: () -> Unit) {
    val n = e.titles.size
    var info by remember { mutableStateOf<JSONObject?>(null) }; var problem by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }; var tries by remember { mutableIntStateOf(0) }
    val values = remember { mutableStateMapOf<String, String>() }; val add = remember { mutableStateMapOf<String, String>() }; val remove = remember { mutableStateMapOf<String, String>() }
    // Which details and tags this kind of title has is asked of the first one.
    LaunchedEffect(tries) { problem = ""; try { info = Api.get("meta/${e.titles[0].key}") } catch (x: java.io.IOException) { problem = x.message ?: "That didn’t load." } }
    fun save() {
        val b = togetherEdit(e.titles.map { it.key }, values, add, remove)
        if (b == null) { problem = "Nothing was changed."; return }
        busy = true; problem = ""
        Api.run {
            try {
                val done = Api.post("meta/batch", JSONObject(b)).optInt("changed", n)
                Api.notice = if (done == 1) "Saved to Plex." else "Saved to Plex for $done titles."; Api.changes++; close()
            } catch (x: java.io.IOException) { problem = x.message ?: "That didn’t work." } finally { busy = false }
        }
    }
    Sheet(if (n == 1) "Edit 1 title" else "Edit $n titles together", close, (if (n == 1) "Save" else "Save to all $n") to ::save, info != null && !busy) {
        Column(Modifier.verticalScroll(rememberScrollState()).widthIn(max = 640.dp), Arrangement.spacedBy(10.dp)) {
            Dim("Only what you fill in changes, on every chosen title, and is locked so Plex keeps it.")
            if (e.left > 0) Dim("Titles on somebody else’s server are left out.")
            if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
            val i = info
            if (i == null) { if (problem.isEmpty()) CircularProgressIndicator() else OutlinedButton({ tries++ }, Modifier.focusRing()) { Text("Try again") }; return@Column }
            i.list("fields").filter { it.s("id") in listOf("year", "contentRating", "studio", "originallyAvailableAt") }.forEach { f ->
                val id = f.s("id")
                OutlinedTextField(values[id] ?: "", { values[id] = it }, Modifier.fillMaxWidth(), singleLine = true, label = { Text(f.s("label")) }, supportingText = { Text(if (id == "originallyAvailableAt") "Like 1994-06-24" else "Leave empty to keep each as it is") })
            }
            i.list("tags").filter { !it.optBoolean("roles") }.forEach { l ->
                val id = l.s("id")
                Head(l.s("label"), Modifier.padding(top = 6.dp))
                OutlinedTextField(add[id] ?: "", { add[id] = it }, Modifier.fillMaxWidth(), singleLine = true, label = { Text("Names to add, separated by commas") })
                OutlinedTextField(remove[id] ?: "", { remove[id] = it }, Modifier.fillMaxWidth(), singleLine = true, label = { Text("Names to take away, separated by commas") })
            }
            Spacer(Modifier.height(24.dp))
        }
    }
}
