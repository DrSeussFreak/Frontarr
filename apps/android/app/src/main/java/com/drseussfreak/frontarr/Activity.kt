package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date
import kotlin.math.roundToInt

// Everything happening on the server, for the owner: the same page as on the web.

private val kinds = listOf("" to "Everything", "play" to "Playing", "signin" to "Sign-ins", "stop" to "Stopped by you", "hook" to "Webhooks sent", "copy" to "Plex copy", "later" to "Offline changes not made", "clash" to "Offline changes too old", "error" to "Problems")
private fun JSONObject.name() = if (s("show").isEmpty()) s("title") else s("show") + ": " + s("title")
fun stamp(s: Long): String = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT).format(Date(s * 1000))

@Composable
fun ActivityPage() {
    var d by remember { mutableStateOf<JSONObject?>(null) }; var problem by remember { mutableStateOf("") }; var look by remember { mutableIntStateOf(0) }
    var q by rememberSaveable { mutableStateOf("") }; var kind by rememberSaveable { mutableStateOf("") }
    var stopping by remember { mutableStateOf<JSONObject?>(null) }; var message by remember { mutableStateOf("") }
    val life = LocalLifecycleOwner.current
    // Live: looks again every 5 seconds, only while the page is on the screen.
    LaunchedEffect(look) { life.repeatOnLifecycle(Lifecycle.State.RESUMED) { while (true) { try { d = Api.get("activity"); problem = "" } catch (e: java.io.IOException) { problem = e.message ?: "Frontarr didn’t answer." }; delay(5000) } } }
    LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        if (problem.isNotEmpty()) item { Text(problem, color = MaterialTheme.colorScheme.error) }
        val a = d
        if (a == null) { if (problem.isEmpty()) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }; return@LazyColumn }
        val streams = a.list("streams")
        item { Head("Playing now" + if (streams.isEmpty()) "" else " (${streams.size})") }
        if (a.s("problem").isNotEmpty()) item { Text(a.s("problem"), color = MaterialTheme.colorScheme.error) }
        else if (streams.isEmpty()) item { Dim("Nobody is playing anything.") }
        else item { Dim("${count(streams.size, "stream")} · ${"%.1f".format(streams.sumOf { it.optDouble("mbps", 0.0) })} Mbps in all · ${streams.count { it.s("mode") == "convert" }} converted") }
        items(streams, key = { "s" + it.s("id") }) { s -> Stream(s) { message = ""; stopping = s } }
        val tasks = a.list("tasks")
        item { Head("Plex is working on", Modifier.padding(top = 8.dp)) }
        if (tasks.isEmpty()) item { Dim("Nothing right now. Scans, matching and analysing show here while they run.") }
        items(tasks) { t -> Work(t.s("title"), t.s("subtitle"), t.optInt("progress", -1) / 100f, "") }
        val rec = a.strings("recording")
        if (rec.isNotEmpty()) { item { Head("Recording now", Modifier.padding(top = 8.dp)) }; items(rec) { Text(it) } }
        val down = a.list("downloads")
        if (down.isNotEmpty()) {
            item { Head("Downloading", Modifier.padding(top = 8.dp)) }
            items(down) { x -> val p = x.optDouble("done", 0.0).toFloat(); Work(x.s("title"), x.s("app").replaceFirstChar { it.uppercase() }, p, listOf("${(p * 100).roundToInt()}%", x.s("status"), if (x.s("left").isEmpty()) "" else x.s("left") + " left").filter { it.isNotEmpty() }.joinToString(" · ")) }
        }
        val c = a.optJSONObject("copy") ?: JSONObject()
        if (c.optBoolean("running")) item { Column { Head("Frontarr is copying from Plex", Modifier.padding(top = 8.dp)); val n = c.optInt("total"); Work(c.s("step") + if (c.s("who").isEmpty()) "" else " for " + Api.person(c.s("who")), "", if (n > 0) c.optInt("done").toFloat() / n else -1f, if (n > 0) "%,d of %,d".format(c.optInt("done"), n) else "") } }
        val names = kinds.toMap(); val want = q.trim().lowercase()
        val all = a.list("history"); val l = all.filter { n -> (kind.isEmpty() || n.s("kind") == kind) && (want.isEmpty() || want in "${n.s("who")} ${Api.person(n.s("who"))} ${n.s("what")} ${names[n.s("kind")]}".lowercase()) }
        item {
            Column(Modifier.padding(top = 8.dp), Arrangement.spacedBy(8.dp)) {
                Head("History")
                OutlinedTextField(q, { q = it }, Modifier.fillMaxWidth().widthIn(max = 480.dp), label = { Text("Search the history") }, singleLine = true)
                Choice("Show", kinds, kind, show = true) { kind = it }
                if (l.isEmpty()) Dim(if (all.isEmpty()) "Nothing yet. What starts and stops playing, sign-ins, streams you stopped, webhooks sent, copies and problems show here, from when Frontarr last started." else "Nothing matches.")
            }
        }
        items(l.take(300)) { n -> Column(Modifier.semantics(true) {}) { Dim(stamp(n.optLong("at")) + " · " + (names[n.s("kind")] ?: n.s("kind")) + if (n.s("who").isEmpty()) "" else " · " + Api.person(n.s("who"))); Text(n.s("what"), color = if (n.optBoolean("ok")) Color.Unspecified else MaterialTheme.colorScheme.error) } }
    }
    stopping?.let { s ->
        AlertDialog({ stopping = null }, { TextButton({ stopping = null; Api.run({ Api.notice = "Stopped."; look++ }) { Api.post("activity/stop", "session" to s.s("id"), "reason" to message) } }, Modifier.focusRing()) { Text("Stop it now") } },
            dismissButton = { TextButton({ stopping = null }, Modifier.focusRing()) { Text("Cancel") } },
            title = { Text("Stop ${Api.person(s.s("who"))} playing “${s.name()}” on ${s.s("device")}?") },
            text = { Column(verticalArrangement = Arrangement.spacedBy(10.dp)) { Text("They see your message on their screen. Stopping streams needs Plex Pass."); OutlinedTextField(message, { message = it }, label = { Text("A message for them (optional)") }) } })
    }
}

@Composable
private fun Tag(t: String, warn: Boolean = false) = Text(t, Modifier.clip(MaterialTheme.shapes.small).background(if (warn) MaterialTheme.colorScheme.errorContainer else MaterialTheme.colorScheme.surfaceVariant).padding(horizontal = 8.dp, vertical = 2.dp), color = if (warn) MaterialTheme.colorScheme.onErrorContainer else MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.labelMedium)

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Stream(s: JSONObject, stop: () -> Unit) = Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp)) {
    Picture(s.s("thumb"), modifier = Modifier.width(72.dp))
    Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
        Text(s.s("show").ifEmpty { s.s("title") }, fontWeight = FontWeight.Bold)
        if (s.s("show").isNotEmpty()) Dim((if (s.optInt("season") > 0) "S${s.optInt("season")} E${s.optInt("episode")} · " else "") + s.s("title"))
        Text(Api.person(s.s("who")) + " on " + s.s("device") + if (s.s("app").isEmpty()) "" else " · " + s.s("app"))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            if (s.s("state") == "paused") Tag("Paused") else if (s.s("state") == "buffering") Tag("Waiting")
            Tag(if (s.optBoolean("home")) "Home" else "Away")
            Tag(when (s.s("mode")) { "stream" -> "Direct stream"; "convert" -> "Converted"; else -> "Direct" }, s.s("mode") == "convert")
            if (s.s("quality").isNotEmpty()) Tag(s.s("quality"))
            if (s.optDouble("mbps", 0.0) > 0) Tag("%.1f Mbps".format(s.optDouble("mbps")))
        }
        if (s.s("why").isNotEmpty()) Dim(s.s("why"))
        val n = s.optLong("duration"); if (n > 0) { LinearProgressIndicator({ (s.optLong("offset").toFloat() / n).coerceIn(0f, 1f) }, Modifier.fillMaxWidth()); Dim(clock(s.optLong("offset")) + " of " + clock(n)) }
        OutlinedButton(stop, Modifier.focusRing().semantics { contentDescription = "Stop ${Api.person(s.s("who"))} playing ${s.name()}" }) { Text("Stop") }
    }
}

@Composable
private fun Work(title: String, sub: String, done: Float, extra: String) = Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(4.dp)) {
    Text(title + if (sub.isEmpty()) "" else " · $sub")
    if (done >= 0) LinearProgressIndicator({ done.coerceIn(0f, 1f) }, Modifier.fillMaxWidth()) else LinearProgressIndicator(Modifier.fillMaxWidth())
    if (extra.isNotEmpty()) Dim(extra)
}
