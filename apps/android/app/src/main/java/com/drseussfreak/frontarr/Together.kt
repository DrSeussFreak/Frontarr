package com.drseussfreak.frontarr

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.SystemClock
import android.provider.Settings
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.json.JSONObject

// Watch together, remote control from another device, share links and the
// Discord status switch. The server's side is together.go.

object Together {
    var room by mutableStateOf<JSONObject?>(null); private set
    /** The room's code from the moment Join is pressed, before the room has answered. */
    var code by mutableStateOf(""); private set
    /** What happened last, for a line in the player. */
    var news by mutableStateOf(""); private set
    var video: Video? = null
    var open: (Play) -> Unit = {}
    /** The app is on screen. In the background it listens only while something plays. */
    var front = false
    private var name = "Android"
    private var begun = false
    private var skew = 0L // the server's clock minus ours, ms
    private var quiet = 0L // until then, what the player does is our own doing
    private var off = 0
    private var gone = 0
    private var settle = false
    private var last: Pair<Long, Long>? = null // where the player was, and when that was
    private var after = "new" // what was sent before the app opened is not for now
    private var loop: Job? = null

    private suspend fun held(path: String, vararg q: Pair<String, String>) = withContext(Dispatchers.IO) { Api.ask("GET", path, q.toMap() + ("name" to name), quiet = true) as? JSONObject ?: JSONObject() }

    fun start(c: Context) {
        name = runCatching { Settings.Global.getString(c.contentResolver, Settings.Global.DEVICE_NAME) }.getOrNull()?.takeIf { it.isNotBlank() } ?: Build.MODEL ?: "Android"
        if (begun) return
        begun = true
        Api.scope.launch { while (true) listen() }
        Api.scope.launch { while (true) { delay(500); look() } }
    }

    // ---- remote control ----
    private suspend fun listen() {
        if (Api.me?.optBoolean("signedIn") != true || Lock.shut || !(front || Sound.playing || video != null)) { delay(3000); return }
        try {
            val r = held("remote/wait", "after" to after)
            after = r.optLong("after").toString()
            r.list("cmds").forEach(::obey)
        } catch (e: java.io.IOException) {
            // An older server doesn't know this: ask seldom.
            delay(when ((e as? Failure)?.code) { 404 -> 300000L; 401, 423 -> 15000L; else -> 6000L })
        }
    }
    private fun obey(c: JSONObject) {
        val pos = c.optLong("pos"); val v = video; val m = Sound.controller
        when {
            c.s("do") == "open" -> if (front) open(Play(c.s("key"), pos, fresh = pos == 0L))
            v != null -> when (c.s("do")) {
                "pause" -> v.player.pause()
                "play" -> v.player.play()
                "stop" -> v.end()
                "next" -> v.next?.let(v::start)
                "seek" -> if (!v.isLive) v.go(maxOf(0, pos))
                "jump" -> if (!v.isLive) v.go(maxOf(0, v.now + pos))
            }
            m != null && m.mediaItemCount > 0 -> when (c.s("do")) {
                "pause" -> m.pause()
                "play" -> m.play()
                "stop" -> Sound.stop()
                "next" -> m.seekToNextMediaItem()
                "seek" -> m.seekTo(maxOf(0, pos))
                "jump" -> m.seekTo(maxOf(0, m.currentPosition + pos))
            }
        }
    }
    suspend fun devices() = held("remote")
    suspend fun tell(id: String, what: String, key: String = "", pos: Long = 0) { Api.post("remote/$id", "do" to what, "key" to key, "pos" to pos) }

    // ---- share links ----
    fun share(c: Context, key: String, at: Long = 0) = Api.run {
        val l = if (at >= 1000) Api.get("share/$key", "t" to "${at / 1000}") else Api.get("share/$key")
        send(c, l.s("title"), l.s("url"))
        if (l.s("note").isNotEmpty()) Api.notice = l.s("note")
    }
    /** The phone's own share sheet; a TV has none, so the link is copied and shown. */
    fun send(c: Context, title: String, url: String) {
        val ok = !c.packageManager.hasSystemFeature("android.software.leanback") && runCatching {
            c.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_SUBJECT, title).putExtra(Intent.EXTRA_TEXT, url), "Share “$title”"))
        }.isSuccess
        if (!ok) { c.getSystemService(ClipboardManager::class.java)?.setPrimaryClip(ClipData.newPlainText(title, url)); Api.notice = "Link to $title:\n$url" }
    }

    // ---- watch together ----
    private val at: Long get() { val r = room ?: return 0; return r.optLong("pos") + if (r.s("state") == "playing") System.currentTimeMillis() + skew - r.optLong("at") else 0 }
    private fun hush(ms: Long) { quiet = SystemClock.elapsedRealtime() + ms; last = null }
    private fun change(v: Video) = obj("state" to if (v.player.playWhenReady) "playing" else "paused", "pos" to v.now, "duration" to (v.info?.optLong("duration") ?: 0))

    suspend fun begin(v: Video) = Api.attempt {
        val r = Api.post("together", change(v).put("key", v.key))
        code = r.s("id"); take(r); hush(1500); follow(r.s("id"))
    }
    /** A code, or a whole link with one in it. */
    fun join(text: String) {
        val c = text.trim().substringAfterLast("together/").uppercase().filter { it.isLetterOrDigit() }
        if (c.isEmpty() || c == room?.s("id")) return
        if (room != null) leave(true)
        code = c; follow(c)
    }
    private fun follow(id: String) {
        off = 0; gone = 0; settle = false
        loop?.cancel()
        loop = Api.scope.launch {
            var misses = 0
            while (code == id) {
                try {
                    val r = room?.let { held("together/$id", "v" to it.s("v")) } ?: held("together/$id")
                    if (code != id) return@launch
                    misses = 0
                    val was = room
                    if (r.s("v") != was?.s("v")) {
                        // Someone coming or going is news too, but nothing for the player to do.
                        val acted = was == null || r.optLong("at") != was.optLong("at")
                        take(r)
                        if (acted && (was == null || !r.optBoolean("byMe"))) obey(r, was == null)
                    }
                } catch (e: java.io.IOException) {
                    if (code != id) return@launch
                    val f = e as? Failure
                    if (f?.code in listOf(403, 404, 409) || ++misses > 6) { leave(true); Api.notice = if ((f?.code ?: 0) > 0) e.message else "The room can’t be reached. You’ve left it."; return@launch }
                    delay(3000)
                }
            }
        }
    }
    private fun take(r: JSONObject) {
        skew = r.optLong("now") - System.currentTimeMillis()
        if (r.s("link").isEmpty()) room?.let { r.put("link", it.s("link")) }
        room = r
    }
    private fun say(s: String) { news = s; Api.scope.launch { delay(4000); if (news == s) news = "" } }
    private fun obey(r: JSONObject, first: Boolean) {
        val to = maxOf(0L, at); val v = video
        if (v == null || v.key != r.s("key")) { hush(6000); settle = true; open(Play(r.s("key"), to, fresh = to == 0L)); return }
        hush(2000)
        val paused = r.s("state") == "paused"
        v.player.playWhenReady = !paused
        if (Math.abs(v.now - to) > (if (paused) 300 else 600)) v.go(to)
        if (!first) when (r.s("what")) {
            "paused" -> say(r.s("by") + " paused.")
            "played" -> say(r.s("by") + " pressed play.")
            "jumped" -> say(r.s("by") + " jumped to " + clock(to) + ".")
            "chose" -> say(r.s("by") + " chose " + r.s("title") + ".")
        }
    }
    private fun send(v: Video, what: String, key: String? = null) {
        val r = room ?: return; val b = change(v).put("what", what)
        hush(2500); off = 0
        // Until the answer comes, take it as said, or the next look would undo it.
        room = r.copy().put("state", b.s("state")).put("pos", b.optLong("pos")).put("at", System.currentTimeMillis() + skew).apply { if (key != null) put("key", key) }
        if (key != null) b.put("key", key)
        Api.run { val n = Api.post("together/" + r.s("id"), b); if (room?.s("id") == n.s("id")) take(n) }
    }
    fun leave(silent: Boolean = false) {
        val id = code
        room = null; code = ""; news = ""
        loop?.cancel(); loop = null
        if (id.isNotEmpty()) Api.scope.launch { runCatching { withContext(Dispatchers.IO) { Api.ask("DELETE", "together/$id") } } }
        if (!silent) Api.notice = if (video != null) "You left the room. Your player carries on by itself." else "You left the room."
    }
    fun reopen() { room?.let { obey(it, true) } }

    /** Twice a second: is this person doing something the room should hear of? */
    private fun look() {
        val r = room ?: return; val v = video; val t = SystemClock.elapsedRealtime()
        if (v == null) { if (t > quiet && ++gone >= 3) { gone = 0; leave() }; return }
        gone = 0
        if (t < quiet || v.message != null || v.info == null || v.upNext != null) { last = null; return }
        if (v.key != r.s("key")) return send(v, "chose", v.key)
        val paused = !v.player.playWhenReady; val now = v.now
        if (settle) { // just opened for the room: line it up now that it plays
            settle = false
            v.player.playWhenReady = r.s("state") != "paused"
            if (Math.abs(now - at) > 600) v.go(maxOf(0, at))
            hush(2500); return
        }
        // A jump goes back, or further ahead than the time that passed. A stall does neither.
        last?.let { (p, w) -> if (now < p - 1500 || now > p + (t - w) + 1500) return send(v, "jumped") }
        last = now to t
        if (paused != (r.s("state") == "paused")) { if (++off >= 2) send(v, if (paused) "paused" else "played"); return }
        off = 0
        // Drifted apart (a slow connection, a stall): catch up quietly.
        if (!paused && Math.abs(now - at) > 4000 && at < (v.info?.optLong("duration") ?: 0) - 2000) { v.go(at); hush(3000) }
    }
}

/** In the player's row of buttons. */
@Composable
fun TogetherButtons(v: Video) {
    if (v.isLive) return
    val c = LocalContext.current; var showing by remember { mutableStateOf(false) }; val r = Together.room
    if (Together.news.isNotEmpty()) Text(Together.news, color = Color(0xccffffff), modifier = Modifier.padding(end = 8.dp))
    TextButton({ if (r != null) showing = true else Api.scope.launch { if (Together.begin(v)) showing = true } }, Modifier.focusRing()) { Text(if (r == null) "Watch together" else "Together (${r.list("members").size})", color = Color.White) }
    TextButton({ Together.share(c, v.key, v.now) }, Modifier.focusRing()) { Text("Share", color = Color.White) }
    if (showing && r != null) Sheet("Watching together", { showing = false }) { RoomDetails { showing = false } }
}

@Composable
fun RoomDetails(done: () -> Unit = {}) {
    val r = Together.room ?: return; val c = LocalContext.current; val id = r.s("id")
    Column(Modifier.verticalScroll(rememberScrollState()), Arrangement.spacedBy(12.dp)) {
        Text("Anyone who signs in to this Frontarr can join with this code or link. Pause, play or jump, and it happens for everyone.")
        Text(id.toList().joinToString(" "), Modifier.semantics { contentDescription = "Room code " + id.toList().joinToString(" ") }, style = MaterialTheme.typography.displaySmall, fontWeight = FontWeight.Bold)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (r.s("link").isNotEmpty()) Button({ Together.send(c, "Watch " + r.s("title") + " together", r.s("link")) }, Modifier.focusRing()) { Text("Share the link") }
            OutlinedButton({ Together.leave(); done() }, Modifier.focusRing()) { Text("Leave the room") }
        }
        Head("In the room")
        r.list("members").forEach { Text(it.s("name") + " on " + it.s("device") + if (it.optBoolean("me")) " (you)" else "") }
    }
}

@Composable
fun TogetherPage() = Column(Modifier.widthIn(max = 720.dp).verticalScroll(rememberScrollState()).padding(16.dp), Arrangement.spacedBy(12.dp)) {
    var code by remember { mutableStateOf("") }
    Text("Watch the same film or episode with someone else, each on your own screen. When one of you pauses, plays or jumps, it happens for everyone.")
    val r = Together.room
    if (r != null) {
        Head("Room " + r.s("id")); Text(r.s("title"))
        OutlinedButton({ Together.reopen() }, Modifier.focusRing()) { Text("Open the player") }
    } else if (Together.code.isNotEmpty()) Dim("Joining room ${Together.code}…")
    Head("Join a room")
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        OutlinedTextField(code, { code = it }, Modifier.weight(1f), label = { Text("Room code or link") }, singleLine = true)
        Button({ Together.join(code); code = "" }, Modifier.focusRing(), enabled = code.isNotBlank()) { Text("Join") }
    }
    Head("Start a room"); Text("Play something, then choose Watch together at the top of the player. You get a code and a link to send.")
}

@Composable
fun RemotePage() {
    var l by remember { mutableStateOf<JSONObject?>(null) }; var problem by remember { mutableStateOf<String?>(null) }
    var skew by remember { mutableLongStateOf(0) }; var now by remember { mutableLongStateOf(System.currentTimeMillis()) }; val scope = rememberCoroutineScope()
    suspend fun refresh() { try { val r = Together.devices(); skew = r.optLong("now") - System.currentTimeMillis(); l = r; problem = null } catch (e: java.io.IOException) { problem = e.message } }
    LaunchedEffect(Unit) { while (true) { if (Together.front) refresh(); delay(2000) } }
    LaunchedEffect(Unit) { while (true) { now = System.currentTimeMillis(); delay(1000) } }
    fun act(id: String, what: String, pos: Long = 0) { scope.launch { Api.attempt { Together.tell(id, what, pos = pos) }; delay(500); refresh() } }
    Column(Modifier.widthIn(max = 720.dp).verticalScroll(rememberScrollState()).padding(16.dp), Arrangement.spacedBy(12.dp)) {
        Text("Your devices that have Frontarr open, and what each is playing. Pause, jump or stop one from here.")
        problem?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        val all = l?.list("devices") ?: listOf()
        all.forEach { d -> key(d.s("id")) {
            val p = d.optJSONObject("playing"); val id = d.s("id"); val me = d.optBoolean("me")
            Surface(Modifier.fillMaxWidth(), MaterialTheme.shapes.large, MaterialTheme.colorScheme.surfaceVariant) { Column(Modifier.padding(14.dp), Arrangement.spacedBy(8.dp)) {
                Head(d.s("name") + if (me) " (this one)" else "")
                if (p == null) Dim("Nothing is playing.")
                else {
                    val paused = p.s("state") == "paused"; val live = p.optBoolean("live"); val total = p.optLong("duration")
                    Text((if (paused) "Paused: " else "Playing: ") + p.s("title"))
                    if (!me && !d.optBoolean("listening")) Dim("Frontarr is closed there, or older than this one, so it can’t be told what to do.")
                    else if (!me) {
                        var drag by remember { mutableStateOf<Float?>(null) }
                        if (!live && total > 0) {
                            val at = drag?.toLong() ?: (p.optLong("pos") + if (paused) 0 else now + skew - p.optLong("at")).coerceIn(0, total)
                            Slider(at.toFloat(), { drag = it }, Modifier.semantics { contentDescription = "Position on " + d.s("name") }, valueRange = 0f..total.toFloat(), onValueChangeFinished = { drag?.let { act(id, "seek", it.toLong()) }; drag = null })
                            Dim(clock(at) + " of " + clock(total))
                        }
                        @OptIn(ExperimentalLayoutApi::class)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Button({ act(id, if (paused) "play" else "pause") }, Modifier.focusRing()) { Text(if (paused) "Play" else "Pause") }
                            if (!live) { OutlinedButton({ act(id, "jump", -10000) }, Modifier.focusRing()) { Text("−10 s") }; OutlinedButton({ act(id, "jump", 30000) }, Modifier.focusRing()) { Text("+30 s") }; OutlinedButton({ act(id, "next") }, Modifier.focusRing()) { Text("Next") } }
                            OutlinedButton({ act(id, "stop") }, Modifier.focusRing()) { Text("Stop") }
                        }
                    }
                }
            } }
        } }
        if (l != null && all.none { !it.optBoolean("me") }) Dim("No other device is open. Open Frontarr on your TV, computer or another phone, signed in as you, and it appears here.")
    }
}

/**
 * On a title: a link, and starting it on another device. With [menu] the two are entries of the page's More
 * and nothing is drawn here but the box of devices: [ask] is the one just chosen ("share" or "elsewhere").
 */
@Composable
fun ShareButtons(key: String, next: Card?, menu: Boolean = false, ask: String = "", asked: () -> Unit = {}) {
    val c = LocalContext.current; var others by remember { mutableStateOf<List<JSONObject>?>(null) }
    fun elsewhere() { Api.run { val l = Together.devices().list("devices").filter { !it.optBoolean("me") && it.optBoolean("listening") }; if (l.isEmpty()) Api.notice = "No other device has Frontarr open. Open it there, signed in as you, and try again." else others = l } }
    LaunchedEffect(ask) { if (ask == "share") Together.share(c, key) else if (ask == "elsewhere") elsewhere(); if (ask.isNotEmpty()) asked() }
    if (!menu) {
        OutlinedButton({ Together.share(c, key) }, Modifier.focusRing()) { Text("Share") }
        if (next != null) OutlinedButton({ elsewhere() }, Modifier.focusRing()) { Text("Play on another device") }
    }
    if (next == null) return
    others?.let { l -> AlertDialog({ others = null }, { TextButton({ others = null }, Modifier.focusRing()) { Text("Cancel") } }, title = { Text("Play on another device") }, text = {
        Column { l.forEach { d -> TextButton({ others = null; Api.run({ Api.notice = "Starting on " + d.s("name") + "." }) { Together.tell(d.s("id"), "open", next.key, next.offset) } }, Modifier.focusRing()) { Text(d.s("name")) } } }
    }) }
}

/** Settings: whether this person's watching shows in Discord. The channel is chosen on the web. */
@Composable
fun DiscordStatus(modifier: Modifier) {
    var s by remember { mutableStateOf<JSONObject?>(null) }
    LaunchedEffect(Unit) { runCatching { s = Api.get("status") } }
    val st = s ?: return
    if (!st.optBoolean("paired")) return
    Head("Discord status", modifier)
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text("Show what I’m watching in Discord", Modifier.weight(1f)); Switch(st.optBoolean("on"), { on -> Api.run { s = Api.post("status", "on" to on) } }, Modifier.focusRing().named("Show what I’m watching in Discord"), enabled = st.s("channel").isNotEmpty()) }
    Dim(if (st.s("channel").isNotEmpty()) "Shown in " + st.s("channelName").ifEmpty { "Discord" } + " while you watch, and taken away when you stop." else if (st.optBoolean("owner")) "Choose the Discord channel in Frontarr in a browser, under Customize." else "The owner hasn’t chosen a Discord channel yet.")
}
