package com.drseussfreak.frontarr

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.StatFs
import android.text.format.Formatter
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/**
 * Films and episodes kept on this device to watch with no connection.
 * The original file comes from Plex through Frontarr. The app fetches it
 * itself, in a service with its own notification, so it carries on in the
 * background. (Android's download manager can't reach a server on the home
 * network, so it isn't used.) Where it was left, and whether it was watched, is kept here
 * and sent to Plex once there is a connection again.
 *
 * A download belongs to the person who made it ("owner": the account's name and
 * the server, as the phone's own copy has it). Everything here that lists, plays,
 * marks or reports downloads covers the signed-in person's own only. Another
 * person's files stay where they are, untouched, for when that person is back.
 */

/** Which person's downloads show now. Signed out: nobody's. Locked: still theirs, when it is the same person. */
fun downloadsPerson(now: String, me: JSONObject): String = when {
    !me.optBoolean("signedIn") -> ""
    me.optBoolean("locked") -> if (now.substringBefore('\n') == me.s("name")) now else ""
    me.s("name").isEmpty() -> now
    else -> keptWho(me)
}
fun downloadOwner(d: JSONObject) = d.s("owner")
/** This person's downloads, by Plex key. Nobody signed in has none. */
fun downloadsOf(all: List<JSONObject>, person: String): Map<String, JSONObject> = if (person.isEmpty()) mapOf() else all.filter { downloadOwner(it) == person }.associateBy { it.s("key") }
/** Downloads from before they had an owner go to this person, once: after it none is left without. */
fun downloadsClaimed(all: List<JSONObject>, person: String): List<JSONObject> = if (person.isEmpty() || all.none { downloadOwner(it).isEmpty() }) all else all.map { if (downloadOwner(it).isEmpty()) it.copy().put("owner", person) else it }
/** The list with this person's downloads replaced by these; everyone else's as they were. */
fun downloadsWith(all: List<JSONObject>, person: String, theirs: Collection<JSONObject>): List<JSONObject> = all.filter { downloadOwner(it) != person } + theirs
/** A folder name for a person's files that tells nothing about them. */
fun downloadsTag(person: String): String = java.security.MessageDigest.getInstance("SHA-256").digest(person.toByteArray()).take(8).joinToString("") { "%02x".format(it) }
/** Who this is whatever they are called: the server's number for them, and the server. Empty from a server too old to say. */
fun downloadsId(me: JSONObject): String = if (me.optLong("id") > 0 && me.s("server").isNotEmpty()) "${me.optLong("id")}\n${me.s("server")}" else ""
/**
 * A person renamed in Plex keeps their downloads. Each download carries its maker's number
 * ("ownerId") beside the name: theirs under an older name follow the new one, theirs without
 * a number get it, and one under this name that is someone else's by number waits for them.
 */
fun downloadsFollowed(all: List<JSONObject>, person: String, id: String): List<JSONObject> {
    if (person.isEmpty() || id.isEmpty()) return all
    fun theirs(d: JSONObject) = d.s("ownerId") == id
    if (all.none { if (theirs(it)) downloadOwner(it) != person else downloadOwner(it) == person }) return all
    return all.map { when {
        theirs(it) -> if (downloadOwner(it) == person) it else it.copy().put("owner", person)
        downloadOwner(it) != person -> it
        it.s("ownerId").isEmpty() -> it.copy().put("ownerId", id)
        else -> it.copy().put("owner", "\n" + it.s("ownerId"))
    } }
}
/** Bytes taken by complete downloads that aren't this person's. */
fun downloadsOthers(all: List<JSONObject>, person: String): Long = all.filter { downloadOwner(it) != person && it.optBoolean("done") }.sumOf { it.optLong("size") }

object Downloads {
    private lateinit var app: Context
    private val list get() = File(app.filesDir, "downloads.json")
    private val posters get() = File(app.filesDir, "posters").apply { mkdirs() }
    // Private to the app: no other app, and nothing over a USB cable, can read it.
    private val folder get() = File(app.filesDir, "downloads").apply { mkdirs() }
    private val sending = Mutex()

    /** Every download on this phone, whoever made it. Never shown: [items] is what the pages read. */
    private var all by mutableStateOf<List<JSONObject>>(listOf())
    /** Whose downloads show: the person signed in, or the last one while the server can't be reached. */
    var person by mutableStateOf("")
        private set
    /** The signed-in person's downloads, by Plex key. */
    var items by mutableStateOf<Map<String, JSONObject>>(mapOf())
        private set
    /** Set while one person is leaving and the next isn't known yet: nothing shows and nothing is sent. */
    private var between = false
    private var personId = ""

    /** The server said who is signed in. Their downloads show; anyone else's wait on the phone, untouched. */
    fun signedIn(me: JSONObject) { val was = between; between = false; be(downloadsPerson(person, me), downloadsId(me)); if (was && !me.optBoolean("locked")) go() }
    /** Someone is switching or signing out: nobody's downloads until the server says who it is now. */
    fun leaving() { between = true; items = mapOf() }
    private fun be(who: String, id: String = "") {
        val changed = who != person
        // Their number, kept for when the server can't say (locked, or no connection): what they download then carries it too.
        val number = id.ifEmpty { if (changed) "" else personId }
        if (changed || number != personId) { person = who; personId = number; Api.prefs.edit().putString("downloadsPerson", who).putString("downloadsId", number).apply() }
        val claimed = downloadsFollowed(downloadsClaimed(all, who), who, number)
        if (claimed !== all) { all = claimed; write() }
        items = downloadsOf(all, who)
        if (changed) {
            progress = mapOf(); speed = mapOf(); since.clear(); Tracked.person(who); go()
            // The home screen's widget and a TV's home row are the new person's at once, not at the next look.
            Api.scope.launch(Dispatchers.IO) { runCatching { Widget.refresh(app) }; runCatching { TvRows.sync(app) } }
        }
    }
    /** Someone is signed in and known: there is a list to report and to add to. */
    val settled get() = !between && person.isNotEmpty()
    /** This very download is still the signed-in person's (not deleted, and nobody else has taken over). */
    fun still(d: JSONObject) = !between && items[d.s("key")]?.let { downloadOwner(it) == downloadOwner(d) } == true
    /** It is still on the phone, though perhaps not this person's to see now. */
    fun kept(d: JSONObject) = all.any { it.s("key") == d.s("key") && downloadOwner(it) == downloadOwner(d) }
    /** What other people's finished downloads take on this phone. */
    fun others() = downloadsOthers(all, person)
    /** The owner clears away what others left here, such as after a person or the server was renamed. */
    fun deleteOthers() {
        all.filter { downloadOwner(it) != person }.forEach { File(it.s("file")).delete(); File(it.s("file") + ".part").delete(); File(it.s("poster")).delete() }
        all = all.filter { downloadOwner(it) == person }; write()
    }

    val opened get() = ::app.isInitialized
    fun context(): Context = app
    fun open(c: Context) {
        app = c.applicationContext
        all = runCatching { JSONArray(list.readText()).objects() }.getOrDefault(listOf())
        // The last person known, so their downloads show with no connection too. Before downloads had owners: whose copy the phone kept.
        person = Api.prefs.getString("downloadsPerson", null) ?: Kept.who
        personId = Api.prefs.getString("downloadsId", "") ?: ""
        be(person, personId)
        Tracked.person(person)
        quality = Api.prefs.getString("downloadQuality", "auto") ?: "auto"
        go()
        Tracked.start()
        // Back online: send what was watched meanwhile, and load the library again if it couldn't be.
        runCatching {
            (app.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager).registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(n: Network) {
                    Api.scope.launch {
                        delay(2500)
                        if (Api.me == null && Api.problem != null && Api.server.isNotEmpty() && !Lock.keepOffline) reload()
                        send()
                        Tracked.soon()
                    }
                }
            })
        }
        // Came home, or left. Asked of the Wi-Fi itself: behind an always-on VPN the network above never changes.
        runCatching {
            var again: Job? = null
            fun moved() { again?.cancel(); again = Api.scope.launch { delay(2500); if (Api.me != null && Api.choose()) Api.changes++ } }
            (app.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager).registerNetworkCallback(
                NetworkRequest.Builder().addTransportType(NetworkCapabilities.TRANSPORT_WIFI).build(), object : ConnectivityManager.NetworkCallback() {
                    override fun onAvailable(n: Network) { Api.scope.launch { moved() } }
                    override fun onLost(n: Network) { Api.scope.launch { moved() } }
                })
        }
    }

    private fun save(m: Map<String, JSONObject>, track: Boolean = true) {
        // A download started, ended or went: the server hears soon.
        if (track && (m.keys != items.keys || m.values.zip(items.values).any { (a, b) -> a.optBoolean("done") != b.optBoolean("done") || a.optBoolean("failed") != b.optBoolean("failed") })) Tracked.soon()
        if (person.isEmpty() || between) return // nobody is signed in: nothing of anyone's changes
        all = downloadsWith(all, person, m.values)
        items = m
        write()
    }
    private fun write() {
        val text = JSONArray(all).toString()
        runCatching { File(app.filesDir, "downloads.json.new").apply { writeText(text) }.renameTo(list) }
    }
    private fun change(key: String, f: (JSONObject) -> Unit) { val d = items[key]?.copy() ?: return; f(d); save(items + (key to d)) }

    /** The download of this title when it is complete. */
    fun ready(key: String): JSONObject? = items[key]?.takeIf { it.optBoolean("done") && File(it.s("file")).exists() }
    fun has(key: String) = items.containsKey(key)

    // ---- getting ----

    private val containers = JSONArray(listOf("mkv", "mp4", "mov", "m4v", "webm", "mpegts", "ts", "m2ts", "avi", "wmv", "asf", "flv", "ogg"))

    /** "auto": the original at home when it isn't huge, a smaller copy elsewhere; "original"; or "smaller". */
    var quality by mutableStateOf("auto")
        private set
    fun pickQuality(q: String) { quality = q; Api.prefs.edit().putString("downloadQuality", q).apply() }
    val qualities = listOf("auto" to "Automatic (recommended)", "original" to "Original, biggest and best", "smaller" to "Smaller, about 0.7 GB an hour")

    /** Starts downloading these, one after another. */
    fun get(cards: List<Card>, summary: String = "") = Api.scope.launch {
        for (c in cards.filter { (it.type == "movie" || it.type == "episode") && !has(it.key) }) {
            Api.attempt { start(c, summary.takeIf { cards.size == 1 } ?: "") }
        }
        check()
    }

    private suspend fun start(c: Card, summary: String) {
        val session = newSession()
        // Frontarr sends the original whenever this phone plays it (always at home: Plex converts at only 1 to 3 times
        // playing speed), and has Plex make a smaller copy only when asked or when the file is very big and comes from away.
        val home = Api.nearest().second
        val i = try {
            ask(c.key, session, quality, home)
        } catch (e: Failure) {
            // A server from before downloads: it can still hand over the original file.
            if (e.offline || e.signedOut || !(e.message ?: "").contains("(error 40")) throw e
            Api.post("play/${c.key}", "session" to session, "quality" to "", "offset" to 0, "version" to 0, "containers" to containers, "video" to Abilities.video, "audio" to Abilities.audio, "subtitles" to true)
        }
        val path = i.s("url")
        if (path.contains(".m3u8")) {
            Api.scope.launch { runCatching { Api.post("progress", "key" to c.key, "session" to session, "state" to "stopped", "time" to 0, "duration" to i.optLong("duration")) } }
            throw Failure("To download “${c.title}”, update Frontarr on the server first.")
        }
        val kind = path.substringBefore('?').substringAfterLast('/').substringAfterLast('.', "mkv").lowercase().takeIf { it.length in 2..4 && it.all(Char::isLetterOrDigit) } ?: "mkv"
        // Each person's files in a folder of their own: two people can keep the same film.
        val mine = person; if (mine.isEmpty() || between) throw Failure("Sign in to download.")
        val file = File(File(folder, downloadsTag(mine)).apply { mkdirs() }, "${c.key}.$kind")
        file.delete()
        val name = if (c.type == "episode") "${c.show} · ${c.number} · ${c.title}" else c.title
        // The poster, so the Downloads page looks right with no connection.
        val poster = File(File(posters, downloadsTag(mine)).apply { mkdirs() }, c.key + ".jpg")
        withContext(Dispatchers.IO) {
            runCatching { Api.image(c.picture)?.let { u -> Api.http.newCall(Request.Builder().url(u).build()).execute().use { r -> if (r.isSuccessful) poster.outputStream().use { o -> r.body!!.byteStream().copyTo(o) } } } }
        }
        i.remove("url"); i.remove("offset"); i.remove("next")
        val d = obj("key" to c.key, "type" to c.type, "title" to c.title, "show" to c.show, "showKey" to c.showKey, "season" to c.season, "episode" to c.episode, "year" to c.year,
            "duration" to (c.duration.takeIf { it > 0 } ?: i.optLong("duration")), "summary" to summary, "poster" to poster.path, "file" to file.path, "path" to path, "name" to name, "done" to false, "converted" to i.optBoolean("converted"), "asked" to quality, "expect" to i.optLong("size"),
            "position" to c.offset, "watched" to c.watched, "pending" to false, "info" to i, "added" to System.currentTimeMillis(), "owner" to mine, "ownerId" to personId)
        if (person != mine || between) return // someone else took over while the server was asked
        save(items + (c.key to d))
        go()
    }
    private suspend fun ask(key: String, session: String, choice: String, home: Boolean) = Api.post("download/$key", "session" to session, "quality" to if (choice == "original") "original" else "",
        "home" to (home && choice == "auto"), "smaller" to (choice == "smaller"), "offset" to 0, "version" to 0,
        "containers" to containers, "video" to Abilities.video, "audio" to Abilities.audio, "subtitles" to true)
    /** A copy Plex makes can't be asked for twice with the same request: ask the server for a new one. */
    internal suspend fun freshCopy(key: String): String? {
        val i = ask(key, newSession(), items[key]?.optString("asked")?.ifEmpty { null } ?: "smaller", Api.nearest().second)
        return i.s("url").takeIf { i.optBoolean("converted") && it.isNotEmpty() && !it.contains(".m3u8") }
    }

    /** The lock is shut, so nothing more can be fetched until someone opens it. */
    @Volatile internal var held = false
    /** Starts the service that fetches whatever isn't finished. */
    fun waiting() = items.values.any { !it.optBoolean("done") && !it.optBoolean("failed") }
    fun go() { held = false; if (waiting()) runCatching { app.startForegroundService(Intent(app, Fetcher::class.java)) } }

    /** Downloads that stopped: start them again. */
    fun again(key: String) { change(key) { it.put("failed", false) }; go() }

    /** quiet: the server asked for it, and hears it's gone straight away. */
    fun delete(key: String, quiet: Boolean = false) {
        val d = items[key] ?: return
        if (!settled) return
        File(d.s("file")).delete(); File(d.s("file") + ".part").delete(); File(d.s("poster")).delete()
        // What was watched still reaches Plex.
        if (d.optBoolean("pending")) Api.scope.launch { sendOne(d) }
        save(items - key, track = !quiet)
    }

    // ---- how far each one is ----

    /** Bytes so far and in all, for downloads still running. */
    var progress by mutableStateOf<Map<String, Pair<Long, Long>>>(mapOf())
        private set

    /** Bytes a second, smoothed, for downloads still running. */
    var speed by mutableStateOf<Map<String, Double>>(mapOf())
        private set
    private val since = mutableMapOf<String, Pair<Long, Long>>()
    internal fun moved(key: String, done: Long, total: Long) {
        progress = progress + (key to (done to if (total > 0) maxOf(total, done + 1) else 0L)) // 0: not known yet
        val now = System.currentTimeMillis(); val s = since[key]
        if (s == null || done < s.second) { since[key] = now to done; return }
        if (now - s.first < 2000) return
        val rate = (done - s.second) * 1000.0 / (now - s.first)
        speed = speed + (key to (speed[key]?.let { it * 0.6 + rate * 0.4 } ?: rate)); since[key] = now to done
    }
    /** " · 12 MB/s · 3 min left" */
    fun pace(c: Context, key: String): String {
        val r = speed[key] ?: return ""; val p = progress[key] ?: return ""
        if (r <= 0) return ""
        val left = if (p.second > p.first && p.second > 0) (p.second - p.first) / r else 0.0
        return " · ${bytes(c, r.toLong())}/s" + if (left <= 0) "" else if (left < 60) " · under a minute left" else " · ${Math.round(left / 60)} min left"
    }
    internal fun finished(key: String, ok: Boolean, why: String = "") {
        progress = progress - key; speed = speed - key; since -= key
        if (has(key)) change(key) { if (ok) it.put("done", true).put("size", File(it.s("file")).length()).remove("why") else it.put("failed", true).put("why", why) }
    }
    /** Kept for the pages that ask; the service reports progress as it goes. */
    fun check() {}

    fun size(d: JSONObject) = if (d.optBoolean("done")) d.optLong("size") else progress[d.s("key")]?.first ?: 0
    fun used() = items.values.sumOf { size(it) }
    fun free() = runCatching { StatFs(folder.path).availableBytes }.getOrDefault(0L)

    // ---- where it was left ----

    /** Where to start this download: where it was left on this device when that hasn't reached Plex yet. */
    fun startAt(key: String, asked: Long, fresh: Boolean): Long {
        val d = ready(key) ?: return asked
        if (fresh) return 0
        if (!d.optBoolean("pending")) return asked
        val at = d.optLong("position"); val dur = d.optLong("duration")
        return if (d.optBoolean("watched") && dur > 0 && at >= dur * 9 / 10) 0 else at
    }
    fun resumeAt(d: JSONObject): Long { val at = d.optLong("position"); val dur = d.optLong("duration"); return if (dur > 0 && at >= dur * 9 / 10) 0 else at }

    /** Plex said where this was left: keep that, unless this device knows better. */
    fun heard(c: Card) { val d = items[c.key] ?: return; if (!d.optBoolean("pending") && (d.optLong("position") != c.offset || d.optBoolean("watched") != c.watched)) change(c.key) { it.put("position", c.offset).put("watched", c.watched) } }

    /** A downloaded title was played this far. Kept, and sent to Plex when that works. */
    fun played(key: String, time: Long, duration: Long) {
        if (!has(key) || time <= 0) return
        change(key) { it.put("position", time).put("pending", true).put("who", Api.me?.s("name") ?: ""); if (duration > 0) { it.put("duration", duration); if (time >= duration * 9 / 10) it.put("watched", true) } }
    }
    /** Plex has this position now. */
    fun sent(key: String, time: Long) { if (items[key]?.optLong("position") == time) change(key) { it.put("pending", false) } }

    /** Sends every position Plex hasn't had yet. Kept for later when it fails. */
    suspend fun send() = sending.withLock { items.values.filter { it.optBoolean("pending") }.forEach { sendOne(it) } }
    private suspend fun sendOne(d: JSONObject) {
        // Sent only as the person who watched it, when several people use this device.
        if (d.s("who").isNotEmpty() && d.s("who") != Api.me?.s("name")) return
        val at = d.optLong("position")
        val ok = runCatching { Api.post("progress", "key" to d.s("key"), "session" to newSession(), "state" to "stopped", "time" to at, "duration" to d.optLong("duration")) }.isSuccess
        if (ok) { sent(d.s("key"), at); Api.changes++ }
    }

    /** The next downloaded episode of the same show. */
    fun after(key: String): Card? {
        val d = items[key] ?: return null
        if (d.s("type") != "episode") return null
        return items.values.filter { it.s("showKey") == d.s("showKey") && it.optBoolean("done") && (it.optInt("season") to it.optInt("episode")).let { (s, e) -> s > d.optInt("season") || s == d.optInt("season") && e > d.optInt("episode") } }
            .minWithOrNull(compareBy({ it.optInt("season") }, { it.optInt("episode") }))?.kept()
    }
}

fun JSONObject.kept() = Card(s("key"), s("type"), s("title"), optInt("year"), "", s("show"), s("showKey"), "", optInt("season"), optInt("episode"), optLong("duration"), Downloads.resumeAt(this), optBoolean("watched"))

/** So the download's progress can show in the notifications. */
fun askToNotify(c: Context) {
    if (Build.VERSION.SDK_INT >= 33 && c.checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED)
        (c as? android.app.Activity)?.requestPermissions(arrayOf(android.Manifest.permission.POST_NOTIFICATIONS), 3)
}

fun bytes(c: Context, n: Long): String = Formatter.formatShortFileSize(c, n)

/** Download, cancel or remove one film or episode. */
@Composable
fun DownloadButton(c: Card, size: Long = 0, summary: String = "") {
    val d = Downloads.items[c.key]; val context = LocalContext.current; var asking by remember { mutableStateOf(false) }
    LaunchedEffect(d?.optBoolean("done")) { while (d != null && !d.optBoolean("done") && !d.optBoolean("failed")) { Downloads.check(); delay(1000) } }
    when {
        d == null -> OutlinedButton({ askToNotify(context); Downloads.get(listOf(c), summary) }, Modifier.focusRing()) { Text("Download" + if (size > 0 && Downloads.quality == "original") " (${bytes(context, size)})" else "") }
        d.optBoolean("failed") -> OutlinedButton({ Downloads.again(c.key) }, Modifier.focusRing()) { Text("Download failed: try again") }
        !d.optBoolean("done") -> OutlinedButton({ asking = true }, Modifier.focusRing()) { val p = Downloads.progress[c.key]; Text("Cancel download" + if (p != null && p.second > 0) " (${p.first * 100 / p.second}%)" else "") }
        else -> OutlinedButton({ asking = true }, Modifier.focusRing()) { Text("Downloaded ✓ · Remove") }
    }
    if (asking) AlertDialog({ asking = false }, { TextButton({ asking = false; Downloads.delete(c.key) }, Modifier.focusRing()) { Text(if (d?.optBoolean("done") == true) "Remove" else "Cancel download") } },
        dismissButton = { TextButton({ asking = false }, Modifier.focusRing()) { Text("Keep it") } }, text = { Text(if (d?.optBoolean("done") == true) "Remove the download of “${c.title}” from this phone? It stays in Plex." else "Stop downloading “${c.title}”?") })
}

/** Everything kept on this device. Also what shows when Frontarr can't be reached. */
@Composable
fun DownloadsPage(offline: Boolean = false) {
    val nav = LocalNav.current; val context = LocalContext.current
    var removing by remember { mutableStateOf<JSONObject?>(null) }
    LaunchedEffect(Unit) { Downloads.send(); while (true) { Downloads.check(); delay(1000) } }
    val all = Downloads.items.values.sortedWith(compareBy({ it.s("show").ifEmpty { it.s("title") }.lowercase() }, { it.optInt("season") }, { it.optInt("episode") }))
    if (all.isEmpty()) return Column(Modifier.fillMaxSize().padding(16.dp)) { TrackedNotes(); QualityLink(); OthersNote(); Empty("Nothing is downloaded yet.\n\nOpen a film or an episode and choose Download to watch it with no connection.") }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        item { Dim((if (offline) "You’re offline, so only downloads can be played.\n" else "") + "Downloads use ${bytes(context, Downloads.used())} · ${bytes(context, Downloads.free())} free on this phone", Modifier.padding(4.dp, 4.dp, 4.dp, 10.dp)) }
        item { TrackedNotes() }
        item { QualityLink() }
        item { OthersNote() }
        items(all, key = { it.s("key") }) { d ->
            val key = d.s("key"); val done = d.optBoolean("done"); val failed = d.optBoolean("failed"); val c = d.kept(); val p = Downloads.progress[key]
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                Row(Modifier.weight(1f).focusRing().clickable(enabled = done) { nav.start(Play(key, c.offset)) }.padding(4.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                    coil.compose.AsyncImage(File(d.s("poster")), null, Modifier.width(56.dp).aspectRatio(2f / 3).clip(MaterialTheme.shapes.small), contentScale = ContentScale.Crop)
                    Column(Modifier.weight(1f), Arrangement.spacedBy(3.dp)) {
                        Text(c.heading, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        if (c.type == "episode") Dim(c.detail, lines = 1) else if (c.year > 0) Dim("${c.year}", lines = 1)
                        when {
                            failed -> { Text("Download failed", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
                                d.optString("why").takeIf { it.isNotEmpty() }?.let { Dim("Why: $it", lines = 3) } }
                            !done -> { val f = if (p != null && p.second > 0) p.first.toFloat() / p.second else 0f
                                Dim(if (p == null || p.second <= 0) "Waiting to download…" else "Downloading ${(f * 100).toInt()}% · ${bytes(context, p.first)} of ${if (d.optBoolean("converted")) "about " else ""}${bytes(context, p.second)}" + Downloads.pace(context, key), lines = 2)
                                LinearProgressIndicator({ f }, Modifier.fillMaxWidth().padding(top = 2.dp)) }
                            else -> Dim(listOf(bytes(context, d.optLong("size")), if (c.watched && c.offset == 0L) "Watched" else if (c.offset > 0) "Left at ${clock(c.offset)}" else length(c.duration), if (d.optBoolean("pending")) "not sent to Plex yet" else "").filter { it.isNotEmpty() }.joinToString(" · "), lines = 2)
                        }
                    }
                }
                Column(horizontalAlignment = Alignment.End) {
                    if (done) Button({ nav.start(Play(key, c.offset)) }, Modifier.focusRing()) { Text(if (c.offset > 0) "Resume" else "Play") }
                    if (failed) Button({ Downloads.again(key) }, Modifier.focusRing()) { Text("Try again") }
                    TextButton({ removing = d }, Modifier.focusRing()) { Text(if (done || failed) "Delete" else "Cancel") }
                }
            }
        }
    }
    removing?.let { d -> AlertDialog({ removing = null }, { TextButton({ removing = null; Downloads.delete(d.s("key")) }, Modifier.focusRing()) { Text("Delete") } },
        dismissButton = { TextButton({ removing = null }, Modifier.focusRing()) { Text("Keep it") } }, text = { Text("Delete the download of “${d.s("title")}” from this phone? It stays in Plex.") }) }
}

/** Other people's downloads are never listed, only that they take room. The owner can clear them away. */
@Composable
fun OthersNote() {
    val n = Downloads.others(); if (n <= 0) return
    val context = LocalContext.current; var asking by remember { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Dim("Other people’s downloads on this phone use ${bytes(context, n)}. They show when that person is signed in.", Modifier.weight(1f), lines = 3)
        if (Api.me?.optBoolean("owner") == true && !Api.onCopy) TextButton({ asking = true }, Modifier.focusRing()) { Text("Delete them") }
    }
    if (asking) AlertDialog({ asking = false }, { TextButton({ asking = false; Downloads.deleteOthers() }, Modifier.focusRing()) { Text("Delete") } },
        dismissButton = { TextButton({ asking = false }, Modifier.focusRing()) { Text("Keep them") } }, text = { Text("Delete every download on this phone that other people made? They stay in Plex.") })
}

/** Downloads the owner removed from this phone, and downloads turned off. */
@Composable
fun TrackedNotes() {
    val removed = Tracked.removed
    if (removed.isNotEmpty()) Card(Modifier.fillMaxWidth().padding(bottom = 8.dp)) {
        Column(Modifier.padding(12.dp), Arrangement.spacedBy(6.dp)) {
            Text(if (removed.size == 1) "The owner removed “${removed[0]}” from this phone." else "The owner removed ${removed.size} downloads from this phone: ${removed.joinToString(", ")}.")
            TextButton({ Tracked.seenRemoved() }, Modifier.focusRing()) { Text("OK") }
        }
    }
    if (Tracked.stopped.isNotEmpty()) Text(Tracked.stopped, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(4.dp, 0.dp, 4.dp, 8.dp))
}

/** What shows when Frontarr can't be reached but something is downloaded. */
@Composable
fun OfflinePage(problem: String) {
    val nav = LocalNav.current
    // A VPN can hide the network coming back, so look quietly every little while.
    LaunchedEffect(Unit) { while (true) { delay(15000); if (!Lock.keepOffline && Api.server.isNotEmpty() && runCatching { Api.get("me") }.isSuccess) { Api.scope.launch { reload(); Downloads.send() }; break } } }
    Column(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing)) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 12.dp).heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("Downloads", Modifier.weight(1f), style = MaterialTheme.typography.titleLarge)
            TextButton({ Api.scope.launch { reload() } }, Modifier.focusRing()) { Text("Try connecting") }
        }
        Dim(problem, Modifier.padding(horizontal = 16.dp), lines = 3)
        Box(Modifier.weight(1f)) { DownloadsPage(offline = true) }
    }
    nav.play?.let { p -> Surface(Modifier.fillMaxSize(), color = androidx.compose.ui.graphics.Color.Black) { VideoPage(p) { nav.play = null } } }
}

/** Fetches downloads one after another, with a notification that shows how far it is. */
class Fetcher : Service() {
    private val scope = kotlinx.coroutines.CoroutineScope(Dispatchers.IO + kotlinx.coroutines.SupervisorJob())
    private var job: kotlinx.coroutines.Job? = null
    private val nm get() = getSystemService(NotificationManager::class.java)
    override fun onBind(i: Intent?): IBinder? = null

    private fun note(text: String, percent: Int): Notification {
        nm.createNotificationChannel(NotificationChannel("downloads", "Downloads", NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val stop = PendingIntent.getService(this, 1, Intent(this, Fetcher::class.java).setAction("stop"), PendingIntent.FLAG_IMMUTABLE)
        return Notification.Builder(this, "downloads").setSmallIcon(android.R.drawable.stat_sys_download).setContentTitle("Downloading").setContentText(text)
            .setProgress(100, maxOf(0, percent), percent < 0).setOngoing(true).setOnlyAlertOnce(true).setContentIntent(open)
            .addAction(Notification.Action.Builder(null, "Cancel", stop).build()).build()
    }

    override fun onStartCommand(i: Intent?, flags: Int, id: Int): Int {
        // Started again by Android after the app was closed.
        if (!Downloads.opened) { Api.open(this); Downloads.open(this) }
        val n = note("Starting…", -1)
        try { if (Build.VERSION.SDK_INT >= 29) startForeground(7, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC) else startForeground(7, n) }
        // Android won't always let a closed app begin again by itself: it carries on when Frontarr is opened.
        catch (e: IllegalStateException) { android.util.Log.w("FrontarrDownload", "not allowed to start: ${e.message}"); paused(); stopSelf(); return START_NOT_STICKY }
        if (i?.action == "stop") {
            // Cancel stops everything that isn't finished.
            job?.cancel()
            kotlinx.coroutines.MainScope().launch { Downloads.items.values.filter { !it.optBoolean("done") }.forEach { Downloads.delete(it.s("key")) } }
            stopSelf(); return START_NOT_STICKY
        }
        nm.cancel(8)
        if (job?.isActive != true) job = scope.launch {
            stayAwake()
            try { do run() while (!Downloads.held && withContext(Dispatchers.Main) { Downloads.waiting() }) } finally { letSleep() }
            withContext(Dispatchers.Main) {
                job = null
                // Something asked for in this very moment starts a new round instead.
                if (Downloads.held && Downloads.waiting()) { paused("Unlock Frontarr to carry on where they stopped."); stopForeground(STOP_FOREGROUND_REMOVE); stopSelf() }
                else if (Downloads.waiting()) Downloads.go() else { stopForeground(STOP_FOREGROUND_REMOVE); stopSelf() }
            }
        }
        return START_STICKY
    }

    // With the screen off the phone would sleep, and its Wi-Fi with it.
    private val cpu by lazy { getSystemService(android.os.PowerManager::class.java).newWakeLock(android.os.PowerManager.PARTIAL_WAKE_LOCK, "Frontarr:download").apply { setReferenceCounted(false) } }
    @Suppress("DEPRECATION") // still what keeps Wi-Fi at full speed with the screen off
    private val wifi by lazy { applicationContext.getSystemService(android.net.wifi.WifiManager::class.java).createWifiLock(android.net.wifi.WifiManager.WIFI_MODE_FULL_HIGH_PERF, "Frontarr:download").apply { setReferenceCounted(false) } }
    private fun stayAwake() { runCatching { cpu.acquire(6 * 60 * 60 * 1000L) }; runCatching { wifi.acquire() } }
    private fun letSleep() { runCatching { if (cpu.isHeld) cpu.release() }; runCatching { if (wifi.isHeld) wifi.release() } }

    /** Android allows six hours of this a day with the app closed, then the service has to stop. What came is kept. */
    override fun onTimeout(startId: Int, type: Int) { job?.cancel(); paused(); stopForeground(STOP_FOREGROUND_REMOVE); stopSelf() }
    private fun paused(text: String = "Open Frontarr to carry on where they stopped.") {
        nm.createNotificationChannel(NotificationChannel("downloads", "Downloads", NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        nm.notify(8, Notification.Builder(this, "downloads").setSmallIcon(android.R.drawable.stat_sys_download_done).setContentTitle("Downloads are paused").setContentText(text).setContentIntent(open).setAutoCancel(true).build())
    }
    private fun online() = runCatching { (getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager).activeNetwork != null }.getOrDefault(true)

    // Two at a time: Plex makes two smaller copies at once about twice as fast.
    private val busy = mutableSetOf<String>()
    private val tries = java.util.concurrent.ConcurrentHashMap<String, Int>()
    private val slow by lazy { Api.http.newBuilder().readTimeout(5, java.util.concurrent.TimeUnit.MINUTES).build() }
    private suspend fun run() = kotlinx.coroutines.coroutineScope { repeat(2) { launch { work() } } }
    private suspend fun work() {
        while (!Downloads.held) {
            val d = withContext(Dispatchers.Main) { Downloads.items.values.firstOrNull { !it.optBoolean("done") && !it.optBoolean("failed") && it.s("key") !in busy }?.also { busy += it.s("key") } } ?: return
            val key = d.s("key")
            var why = ""
            val ok = try { fetch(d); true } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Failure) { if (e.locked) Downloads.held = true; why = e.message ?: ""; false } catch (e: Exception) {
                why = "${e.javaClass.simpleName}: ${e.message ?: "no detail"}"; android.util.Log.w("FrontarrDownload", "${d.s("key")}: $why"); false }
            withContext(Dispatchers.Main) { busy -= key }
            if (!withContext(Dispatchers.Main) { Downloads.still(d) }) continue // deleted meanwhile, or someone else is signed in now
            if (Downloads.held && !ok) continue // kept as it is, for when the lock is opened
            if (ok) withContext(Dispatchers.Main) { Downloads.finished(key, true) }
            else {
                // Lost the connection: wait, and carry on from where it stopped.
                // With no network at all it waits, however long, without counting it as a try.
                if (!online()) {
                    nm.notify(7, note("Waiting for the connection… ${d.s("name")}", -1))
                    while (!online() && withContext(Dispatchers.Main) { Downloads.still(d) }) delay(3000)
                    delay(3000); continue
                }
                val t = (tries[key] ?: 0) + 1; tries[key] = t
                if (t >= 6) withContext(Dispatchers.Main) { Downloads.finished(key, false, why) }
                else { nm.notify(7, note("Waiting for the connection… ${d.s("name")}", -1)); delay(10000L * t) }
            }
        }
    }

    private suspend fun fetch(d: JSONObject) {
        val key = d.s("key"); val whole = File(d.s("file")); val converted = d.optBoolean("converted")
        // Written beside, and named only when complete, so a broken file is never played.
        val file = File(whole.path + ".part")
        if (converted) file.delete() // a copy being made can't carry on halfway: start it again
        val have = if (file.exists()) file.length() else 0L
        // Each try at a copy gets a new request, so a fix on the server or an ended Plex session never sticks.
        val path = if (converted) Downloads.freshCopy(key) ?: d.s("path") else d.s("path")
        // The home address whenever it answers.
        val req = Request.Builder().url(Api.nearest().first + path).apply { if (have > 0) header("Range", "bytes=$have-") }.build()
        // Plex may think a while before a copy's first bytes.
        (if (converted) slow else Api.http).newCall(req).execute().use { r ->
            if (r.code == 423) { withContext(Dispatchers.Main) { Lock.refused() }; throw Failure("Frontarr is locked.", locked = true) }
            if (r.code != 200 && r.code != 206) throw java.io.IOException("HTTP ${r.code} " + (runCatching { r.body?.string()?.take(200) }.getOrNull() ?: ""))
            val append = r.code == 206
            val body = r.body ?: throw java.io.IOException("empty")
            val start = if (append) have else 0L
            // A copy's size isn't known ahead (Plex's bitrate is only a ceiling, often three times too much), so how
            // far it has got is read from the film's own clock inside the file, and the size worked out from that.
            val length = d.optLong("duration"); val clock = if (converted && length > 0 && !append) FilmClock(length) else null
            var total = if (body.contentLength() > 0) start + body.contentLength() else if (clock != null) -1L else d.optLong("expect").takeIf { it > 0 } ?: -1L
            var done = start; var shown = 0L
            val began = System.currentTimeMillis()
            try { java.io.FileOutputStream(file, append).use { out ->
                val buf = ByteArray(256 * 1024); val inp = body.byteStream()
                while (true) {
                    val n = inp.read(buf); if (n < 0) break
                    out.write(buf, 0, n); done += n
                    if (clock != null) { clock.read(buf, n); if (clock.ms > 20_000) total = maxOf(done + 1, (done.toDouble() * length / clock.ms).toLong()) }
                    val now = System.currentTimeMillis()
                    if (now - shown > 1000) {
                        shown = now; tries.remove(key) // it's coming in again, so earlier trouble no longer counts
                        // Deleted: the part goes too. Another person signed in: it waits as it is for its owner.
                        if (!withContext(Dispatchers.Main) { if (Downloads.still(d)) { Downloads.moved(key, done, total); true } else false }) { if (!withContext(Dispatchers.Main) { Downloads.kept(d) }) file.delete(); return }
                        nm.notify(7, note(d.s("name") + Downloads.pace(this@Fetcher, key), if (total > 0) minOf(99, (done * 100 / total).toInt()) else -1))
                    }
                }
            } } catch (e: java.io.IOException) {
                // Say how far it got and how long it took, so a stall can be told from a refusal.
                throw java.io.IOException("${e.message ?: e.javaClass.simpleName}, after ${done / 1_000_000} MB of ${if (total > 0) "${total / 1_000_000} MB" else "unknown"} in ${(System.currentTimeMillis() - began) / 1000} s (HTTP ${r.code})")
            }
            if (body.contentLength() > 0 && done < start + body.contentLength()) throw java.io.IOException("cut off")
            // A copy that Plex stopped making partway is not kept as if it were whole.
            if (clock != null && clock.ms > 0 && length - clock.ms > maxOf(90_000L, length / 30)) { file.delete(); throw java.io.IOException("Plex ended the copy early, at ${clock.ms / 60_000} of ${length / 60_000} minutes") }
        }
        // The original must be exactly as big as Plex says; a copy must have something in it.
        val want = if (converted) 0L else (JSONObject(d.optJSONObject("info")?.toString() ?: "{}").optLong("size"))
        if (want > 0 && file.length() != want || file.length() < 1_000_000) { val n = file.length(); file.delete(); throw java.io.IOException(if (converted) "Plex ended the copy after only $n bytes" else "incomplete: $n of $want bytes") }
        if (!file.renameTo(whole)) throw java.io.IOException("rename")
    }

    override fun onDestroy() { scope.cancel(); letSleep(); super.onDestroy() }
}

/**
 * Follows a Matroska file as it arrives and says how far into the film it has
 * got, from the time written at the start of each cluster. Nothing else in a
 * copy that is still being made tells how much is left.
 */
internal class FilmClock(private val length: Long) {
    /** Milliseconds of film received so far; 0 while unknown. */
    var ms = 0L; private set
    private var off = false
    private var tail = ByteArray(0)
    fun read(buf: ByteArray, n: Int) {
        if (off || n <= 0) return
        // What straddles two reads is looked at once more, joined.
        if (tail.isNotEmpty()) { val head = minOf(n, 32); val j = ByteArray(tail.size + head); tail.copyInto(j); buf.copyInto(j, tail.size, 0, head); scan(j, j.size) }
        scan(buf, n)
        tail = buf.copyOfRange(maxOf(0, n - 32), n)
    }
    private fun scan(a: ByteArray, len: Int) {
        var i = 0; val end = len - 32
        while (i < end) {
            val b = a[i]
            if (b == 0x1F.toByte() && a[i + 1] == 0x43.toByte() && a[i + 2] == 0xB6.toByte() && a[i + 3] == 0x75.toByte()) {
                // Cluster: its size, then the time (element E7) comes first.
                val s = a[i + 4].toInt() and 0xFF
                val w = if (s == 0) 0 else Integer.numberOfLeadingZeros(s) - 23
                // A checksum (BF, four bytes) may stand before the time.
                var j = i + 4 + w
                if (w in 1..8 && a[j] == 0xBF.toByte() && a[j + 1] == 0x84.toByte()) j += 6
                if (w in 1..8 && a[j] == 0xE7.toByte()) {
                    val l = (a[j + 1].toInt() and 0xFF) - 0x80
                    if (l in 1..8) { var v = 0L; for (k in 0 until l) v = (v shl 8) or (a[j + 2 + k].toLong() and 0xFF); if (v >= ms && v <= length + length / 20) ms = v }
                }
                i += 4; continue
            }
            // Times count in milliseconds unless the file says otherwise (element 2AD7B1); then this clock stays out of it.
            if (b == 0x2A.toByte() && a[i + 1] == 0xD7.toByte() && a[i + 2] == 0xB1.toByte() && ms == 0L) {
                val l = (a[i + 3].toInt() and 0xFF) - 0x80
                if (l in 1..8) { var v = 0L; for (k in 0 until l) v = (v shl 8) or (a[i + 4 + k].toLong() and 0xFF); if (v != 1_000_000L && v in 1..1_000_000_000L) { off = true; ms = 0; return } }
            }
            i++
        }
    }
}

/** How big downloads are. Automatic copies the original at home, where that is quickest, unless it is huge. */
/** Where the choice used to be on the Downloads page: what is chosen, and the way to Settings, where it lives now. */
@Composable
fun QualityLink() = Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
    Dim("Download quality: " + (Downloads.qualities.firstOrNull { it.first == Downloads.quality }?.second ?: ""), Modifier.weight(1f))
    TextButton({ Keys.go = "settings" }, Modifier.focusRing()) { Text("Change in Settings") }
}

@Composable
fun QualityChoice() = Choice("Download quality", Downloads.qualities, Downloads.quality, show = true, modifier = Modifier.padding(bottom = 8.dp)) { Downloads.pickQuality(it) }
