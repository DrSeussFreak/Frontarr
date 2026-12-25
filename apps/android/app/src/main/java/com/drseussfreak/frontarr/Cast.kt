package com.drseussfreak.frontarr

import android.content.Context
import android.net.Uri
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.mediarouter.media.MediaControlIntent
import androidx.mediarouter.media.MediaRouteSelector
import androidx.mediarouter.media.MediaRouter
import com.google.android.gms.cast.CastMediaControlIntent
import com.google.android.gms.cast.MediaInfo
import com.google.android.gms.cast.MediaLoadRequestData
import com.google.android.gms.cast.MediaMetadata
import com.google.android.gms.cast.MediaSeekOptions
import com.google.android.gms.cast.MediaStatus
import com.google.android.gms.cast.framework.CastContext
import com.google.android.gms.cast.framework.CastOptions
import com.google.android.gms.cast.framework.CastSession
import com.google.android.gms.cast.framework.CastState
import com.google.android.gms.cast.framework.OptionsProvider
import com.google.android.gms.cast.framework.SessionManagerListener
import com.google.android.gms.cast.framework.SessionProvider
import com.google.android.gms.cast.framework.media.CastMediaOptions
import com.google.android.gms.cast.framework.media.NotificationOptions
import com.google.android.gms.cast.framework.media.RemoteMediaClient
import com.google.android.gms.common.ConnectionResult
import com.google.android.gms.common.GoogleApiAvailability
import com.google.android.gms.common.images.WebImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.InetAddress
import java.net.URI

/** Named in the manifest: Google's own player on the Chromecast, and a notice with Pause and Stop. */
class CastSetup : OptionsProvider {
    override fun getCastOptions(c: Context): CastOptions = CastOptions.Builder()
        .setReceiverApplicationId(CastMediaControlIntent.DEFAULT_MEDIA_RECEIVER_APPLICATION_ID)
        .setStopReceiverApplicationWhenEndingSession(true)
        .setCastMediaOptions(CastMediaOptions.Builder().setNotificationOptions(NotificationOptions.Builder().setTargetActivityClassName(MainActivity::class.java.name).build()).build())
        .build()
    override fun getAdditionalSessionProviders(c: Context): List<SessionProvider>? = null
}

/** Films and episodes on a Chromecast. The Chromecast fetches the video from
 *  the server by itself; the phone only says what, and keeps the place. */
object Cast {
    /** A Chromecast is on this network. */
    var near by mutableStateOf(false)
    /** The name of the one in use, or empty. */
    var device by mutableStateOf("")
    val on get() = device.isNotEmpty()
    var info by mutableStateOf<JSONObject?>(null)
    var title by mutableStateOf("")
    var message by mutableStateOf("")
    var playing by mutableStateOf(false)
    var time by mutableLongStateOf(0)
    var upNext by mutableStateOf<Card?>(null)
    var asking by mutableStateOf(false)
    var countdown by mutableIntStateOf(0)
    var quality by mutableStateOf("")
    var version by mutableIntStateOf(0)
    val duration get() = info?.optLong("duration") ?: 0
    val next: Card? get() = queue.firstOrNull() ?: info?.optJSONObject("next")?.card()
    val skip get() = info?.list("markers")?.firstOrNull { it.s("type") in listOf("intro", "credits") && time >= it.optLong("startTimeOffset") && time < it.optLong("endTimeOffset") - 1000 }

    private var context: CastContext? = null
    private var session: CastSession? = null
    private var client: RemoteMediaClient? = null
    private var key = ""
    private var who = 0
    private var queue = listOf<Card>()
    private var from = 0
    private var player = ""
    private var base = 0L // where a converted stream begins
    private var loaded = false
    private var job: Job? = null
    private var count: Job? = null
    private var ticking: Job? = null
    private fun me() = (Api.server + " " + (Api.me?.s("name") ?: "")).hashCode()

    /** Televisions, and devices without Google's services, have no casting. */
    fun open(c: Context, isTv: Boolean) {
        if (context != null || isTv || GoogleApiAvailability.getInstance().isGooglePlayServicesAvailable(c) != ConnectionResult.SUCCESS) return
        runCatching {
            CastContext.getSharedInstance(c.applicationContext, Runnable::run).addOnSuccessListener(c.mainExecutor) { x ->
                if (context != null) return@addOnSuccessListener
                context = x
                near = x.castState != CastState.NO_DEVICES_AVAILABLE
                x.addCastStateListener { near = it != CastState.NO_DEVICES_AVAILABLE }
                x.sessionManager.addSessionManagerListener(sessions, CastSession::class.java)
                x.sessionManager.currentCastSession?.takeIf { it.isConnected }?.let(::connected)
            }
        }
    }
    private val sessions = object : SessionManagerListener<CastSession> {
        override fun onSessionStarting(s: CastSession) {}
        override fun onSessionStarted(s: CastSession, id: String) = connected(s)
        override fun onSessionStartFailed(s: CastSession, e: Int) { Api.notice = "That Chromecast didn’t answer. Check that it’s on and on the same Wi-Fi." }
        override fun onSessionEnding(s: CastSession) { place() }
        override fun onSessionEnded(s: CastSession, e: Int) = gone()
        override fun onSessionResuming(s: CastSession, id: String) {}
        override fun onSessionResumed(s: CastSession, wasSuspended: Boolean) = connected(s)
        override fun onSessionResumeFailed(s: CastSession, e: Int) = gone()
        override fun onSessionSuspended(s: CastSession, reason: Int) {}
    }
    private val status = object : RemoteMediaClient.Callback() { override fun onStatusUpdated() = look() }

    private fun connected(s: CastSession) {
        client?.unregisterCallback(status)
        session = s; client = s.remoteMediaClient; device = s.castDevice?.friendlyName?.ifEmpty { null } ?: "Chromecast"
        client?.registerCallback(status)
        // The app was closed and opened again while this played on.
        if (info == null) client?.mediaInfo?.customData?.takeIf { it.s("app") == "frontarr" && it.optInt("who") == me() }?.let { d ->
            key = d.s("key"); player = d.s("session"); base = d.optLong("base"); who = d.optInt("who"); title = d.s("title"); from = d.optInt("from"); quality = d.s("quality"); version = d.optInt("version")
            info = d.optJSONObject("info"); loaded = true
        }
        look(); tick()
    }
    private fun gone() {
        if (!on) return
        report("stopped"); job?.cancel(); count?.cancel(); ticking?.cancel(); client?.unregisterCallback(status)
        client = null; session = null; device = ""; clear()
        Api.scope.launch { delay(700); Api.changes++ }
    }
    private fun clear() { info = null; title = ""; message = ""; playing = false; time = 0; loaded = false; upNext = null; asking = false; key = ""; queue = listOf() }
    private fun place() { client?.let { if (loaded && it.hasMediaSession()) time = base + it.approximateStreamPosition } }

    private fun tick() {
        ticking?.cancel()
        ticking = Api.scope.launch {
            var n = 0
            while (true) {
                delay(1000)
                place()
                if (++n % 10 == 0 && loaded) report(if (playing) "playing" else "paused")
                Sleep.tick()
                if (!playing) continue
                if (Sleep.due()) client?.pause()
                when (val b = Bed.check()) { null -> {}; 0 -> { stop(); Api.notice = "It’s bedtime now. Good night!" }; else -> Api.notice = "Bedtime in $b minutes." }
            }
        }
    }
    /** Something changed on the Chromecast: started, paused there, or at its end. */
    private fun look() {
        val c = client ?: return
        if (!loaded) return
        val was = playing
        playing = c.isPlaying
        message = if (c.isBuffering || c.isLoadingNextItem) "Loading…" else ""
        place()
        if (was != playing) report(if (playing) "playing" else "paused")
        if (c.playerState == MediaStatus.PLAYER_STATE_IDLE) when (c.idleReason) {
            MediaStatus.IDLE_REASON_FINISHED -> finished()
            MediaStatus.IDLE_REASON_ERROR -> failed()
            // Someone sent something else to it, or stopped it with another remote.
            MediaStatus.IDLE_REASON_CANCELED, MediaStatus.IDLE_REASON_INTERRUPTED -> { report("stopped"); clear() }
        }
    }
    private fun failed() {
        val direct = info?.optBoolean("direct") == true
        loaded = false; playing = false
        // A file it should have opened but couldn't: let Plex convert it.
        if (direct && quality.isEmpty()) { quality = "1080"; load(time) } else message = "This couldn’t be played on $device. Try a lower quality."
    }

    fun start(p: Play) {
        if (loaded) report("stopped")
        count?.cancel(); upNext = null; asking = false
        key = p.key; queue = p.queue; from = p.from; quality = Api.settings.s("quality"); version = 0; who = me(); player = newSession(); info = null; title = ""
        load(if (p.fresh) 0 else p.at)
    }
    fun load(at: Long) {
        job?.cancel(); loaded = false; playing = false; time = at; message = "Starting…"
        job = Api.scope.launch {
            try {
                val i = Api.post("cast/$key", "session" to player, "quality" to quality, "offset" to at / 1000, "version" to version, "from" to from)
                Bed.from(i)
                val direct = i.optBoolean("direct")
                val show = i.s("show"); val number = "S" + i.optInt("season") + " E" + i.optInt("episode")
                title = if (show.isEmpty()) i.s("title") else show + " · " + number + " · " + i.s("title")
                base = if (direct) 0 else at
                val root = reachable(Api.server)
                val words = MediaMetadata(if (show.isEmpty()) MediaMetadata.MEDIA_TYPE_MOVIE else MediaMetadata.MEDIA_TYPE_TV_SHOW).apply {
                    putString(MediaMetadata.KEY_TITLE, show.ifEmpty { i.s("title") })
                    if (show.isNotEmpty()) putString(MediaMetadata.KEY_SUBTITLE, number + " · " + i.s("title"))
                    if (i.s("picture").isNotEmpty()) addImage(WebImage(Uri.parse(root + i.s("picture"))))
                }
                // Kept with the video, so the app finds its place again after it was closed. No address in it but the video's own.
                val keep = JSONObject(i.toString()).apply { listOf("url", "picture").forEach(::remove) }
                val own = obj("app" to "frontarr", "who" to who, "key" to key, "session" to player, "base" to base, "from" to from, "quality" to quality, "version" to version, "title" to title, "info" to keep)
                val url = root + i.s("url")
                val media = MediaInfo.Builder(url).setContentUrl(url).setStreamType(MediaInfo.STREAM_TYPE_BUFFERED).setContentType(i.s("mime")).setMetadata(words).setCustomData(own).build()
                val c = client ?: return@launch
                info = i
                c.load(MediaLoadRequestData.Builder().setMediaInfo(media).setAutoplay(true).setCurrentTime(if (direct) at else 0).build()).setResultCallback { r ->
                    if (info !== i) return@setResultCallback // something else was started since
                    if (!r.status.isSuccess) { failed(); return@setResultCallback }
                    loaded = true
                    // Plex may list the whole film instead of what's left of it.
                    if (base > 0 && c.streamDuration > duration - at + 60000) { base = 0; c.seek(MediaSeekOptions.Builder().setPosition(at).build()) }
                    look()
                }
            } catch (e: java.io.IOException) { message = e.message ?: "" }
        }
    }
    /** A Chromecast asks Google for names, not the router, so a name only this
     *  network knows is sent as its number. */
    private suspend fun reachable(server: String): String = withContext(Dispatchers.IO) {
        if (!server.startsWith("http://")) return@withContext server
        runCatching {
            val u = URI(server); val a = InetAddress.getByName(u.host)
            if (a.isSiteLocalAddress && a.hostAddress != null) "http://" + a.hostAddress + (if (u.port > 0) ":" + u.port else "") + (u.path ?: "") else server
        }.getOrDefault(server)
    }

    fun toggle() { client?.togglePlayback() }
    fun go(t: Long) {
        val to = t.coerceIn(0, maxOf(0, duration - 1000))
        if (!loaded || to < base) return load(to)
        time = to; client?.seek(MediaSeekOptions.Builder().setPosition(to - base).build())
    }
    fun skipNow() { val s = skip ?: return; val n = next; if (s.s("type") == "credits" && n != null) play(n) else go(s.optLong("endTimeOffset")) }
    fun choose(kind: String, id: Int) { val at = time; val part = info?.optLong("part") ?: return; Api.run({ load(at) }) { Api.post("tracks", "key" to key, "part" to part, kind to id) } }
    /** 0 to 1. */
    var volume: Float
        get() = session?.volume?.toFloat() ?: 0f
        set(v) { runCatching { session?.volume = v.toDouble() } }

    private fun finished() {
        loaded = false; playing = false; time = duration; report("stopped")
        val n = next
        if (Sleep.takeEnd() || n == null || !Api.settings.optBoolean("autoplay", true)) { clear(); Api.changes++; return }
        val after = Idle.after(); Idle.run++
        asking = after > 0 && Idle.run >= after
        upNext = n; countdown = if (asking) 60 else 8
        count?.cancel()
        count = Api.scope.launch { while (countdown > 0) { delay(1000); countdown-- }; if (asking) { Idle.run = 0; stop() } else play(n) }
    }
    fun play(c: Card) {
        val rest = if (queue.firstOrNull() == c) queue.drop(1) else queue
        start(Play(c.key, if (rest.size < queue.size) 0 else c.offset, rest, from = from))
    }
    fun keepWatching() { Idle.run = 0; upNext?.let(::play) }
    /** Stops the video and lets go of the Chromecast. */
    fun stop() { count?.cancel(); val c = context; if (c == null) gone() else runCatching { c.sessionManager.endCurrentSession(true) }.onFailure { gone() } }

    private fun report(state: String) {
        val i = info ?: return
        // Someone else is using the app now: this isn't theirs.
        if (who != me() || key.isEmpty()) return
        val b = obj("key" to key, "session" to player, "state" to state, "time" to time, "duration" to i.optLong("duration"))
        Api.scope.launch { runCatching { Api.post("progress", b) } }
    }

    val selector: MediaRouteSelector get() = context?.mergedSelector ?: MediaRouteSelector.Builder().addControlCategory(MediaControlIntent.CATEGORY_REMOTE_PLAYBACK).build()
}

/** "Cast", wherever there's a Chromecast to use. */
@Composable
fun CastButton(color: androidx.compose.ui.graphics.Color = androidx.compose.ui.graphics.Color.Unspecified) {
    if (!Cast.near && !Cast.on) return
    var open by remember { mutableStateOf(false) }
    TextButton({ open = true }, Modifier.focusRing()) { Text(if (Cast.on) "Casting" else "Cast", color = color) }
    if (open) CastDevices { open = false }
}

@Composable
fun CastDevices(close: () -> Unit) {
    if (Cast.on) return AlertDialog(close, { TextButton({ close(); Cast.stop() }, Modifier.focusRing()) { Text("Stop casting") } }, dismissButton = { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text("Playing on ${Cast.device}") }, text = { Text("Films and episodes you start here play there.") })
    val context = LocalContext.current
    val router = remember { MediaRouter.getInstance(context.applicationContext) }
    fun list() = router.routes.filter { it.isEnabled && !it.isDefaultOrBluetooth && it.matchesSelector(Cast.selector) }.sortedBy { it.name.lowercase() }
    var found by remember { mutableStateOf(list()) }
    DisposableEffect(router) {
        val back = object : MediaRouter.Callback() {
            override fun onRouteAdded(r: MediaRouter, x: MediaRouter.RouteInfo) { found = list() }
            override fun onRouteRemoved(r: MediaRouter, x: MediaRouter.RouteInfo) { found = list() }
            override fun onRouteChanged(r: MediaRouter, x: MediaRouter.RouteInfo) { found = list() }
        }
        router.addCallback(Cast.selector, back, MediaRouter.CALLBACK_FLAG_PERFORM_ACTIVE_SCAN)
        onDispose { router.removeCallback(back) }
    }
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Cancel") } }, title = { Text("Play on") }, text = {
        Column {
            found.forEach { r -> Column(Modifier.fillMaxWidth().focusRing().clickable(role = Role.Button) { close(); r.select() }.padding(8.dp, 12.dp)) {
                // The name its owner gave it is left as it is.
                androidx.compose.material3.Text(r.name, fontWeight = FontWeight.Medium); r.description?.let { Dim(it, lines = 1) }
            } }
            if (found.isEmpty()) Row(Modifier.padding(8.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { CircularProgressIndicator(Modifier.size(24.dp)); Text("Looking for a Chromecast on this Wi-Fi…") }
        }
    })
}

/** Along the bottom of every page while a Chromecast is in use. */
@Composable
fun CastBar() {
    if (!Cast.on) return
    var more by remember { mutableStateOf(false) }
    val n = Cast.upNext; val s = Cast.skip
    Surface(color = MaterialTheme.colorScheme.surfaceVariant) {
        Row(Modifier.fillMaxWidth().padding(8.dp, 6.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f).focusRing().clickable(enabled = Cast.info != null || n != null, onClickLabel = "Show the controls") { more = true }.padding(4.dp)) {
                Name(if (n != null) Tr.of(if (Cast.asking) "Still watching?" else "Up next") else Cast.title.ifEmpty { Tr.of("Nothing playing") }, maxLines = 1, fontWeight = FontWeight.Medium)
                Dim(if (n != null) n.heading + " · " + n.detail else Cast.message.ifEmpty { "Playing on ${Cast.device}" }, lines = 1)
            }
            if (n != null) TextButton({ if (Cast.asking) Cast.keepWatching() else Cast.play(n) }, Modifier.focusRing()) { Text(if (Cast.asking) "Keep watching" else "Play now (${Cast.countdown})") }
            else if (Cast.info != null) {
                if (s != null) TextButton({ Cast.skipNow() }, Modifier.focusRing()) { Text(if (s.s("type") == "intro") "Skip intro" else if (Cast.next != null) "Next episode" else "Skip credits") }
                TextButton({ Cast.toggle() }, Modifier.focusRing()) { Text(if (Cast.playing) "Pause" else "Play") }
            }
            TextButton({ Cast.stop() }, Modifier.focusRing()) { Text("Stop") }
        }
    }
    if (more && Cast.info != null) CastSheet { more = false }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CastSheet(close: () -> Unit) = ModalBottomSheet(close, sheetState = rememberModalBottomSheetState(true)) {
    val i = Cast.info
    if (i == null) { LaunchedEffect(Unit) { close() }; return@ModalBottomSheet }
    Column(Modifier.fillMaxWidth().padding(20.dp, 0.dp, 20.dp, 32.dp), Arrangement.spacedBy(10.dp), Alignment.CenterHorizontally) {
        Name(Cast.title, style = MaterialTheme.typography.titleLarge, textAlign = androidx.compose.ui.text.style.TextAlign.Center); Dim(Cast.message.ifEmpty { "Playing on ${Cast.device}" })
        val d = maxOf(1L, Cast.duration)
        var drag by remember { mutableStateOf<Float?>(null) }
        Slider(drag ?: minOf(Cast.time, d).toFloat(), { drag = it }, Modifier.widthIn(max = 560.dp).semantics { contentDescription = Tr.of("Place in the video") }, valueRange = 0f..d.toFloat(), onValueChangeFinished = { drag?.let { Cast.go(it.toLong()) }; drag = null })
        Dim(clock(drag?.toLong() ?: Cast.time) + " of " + clock(Cast.duration))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton({ Cast.go(Cast.time - 10000) }, Modifier.focusRing()) { Text("Back 10 s") }
            Button({ Cast.toggle() }, Modifier.focusRing()) { Text(if (Cast.playing) "Pause" else "Play") }
            OutlinedButton({ Cast.go(Cast.time + 30000) }, Modifier.focusRing()) { Text("On 30 s") }
        }
        Row(Modifier.horizontalScroll(rememberScrollState()), verticalAlignment = Alignment.CenterVertically) {
            fun tracks(k: String) = i.list(k).map { it.s("id") to it.s("title") }
            fun now(k: String) = i.list(k).firstOrNull { it.optBoolean("selected") }?.s("id") ?: "0"
            if (i.list("audio").size > 1) Choice("Sound", tracks("audio"), now("audio")) { Cast.choose("audio", it.toInt()) }
            if (i.list("subtitles").isNotEmpty()) Choice("Subtitles", listOf("0" to "None") + tracks("subtitles"), now("subtitles")) { Cast.choose("subtitles", it.toInt()) }
            if (i.list("chapters").size > 1) Choice("Chapters", i.list("chapters").map { it.s("start") to clock(it.optLong("start")) + "  " + it.s("title") }, "") { Cast.go(it.toLong()) }
            if (i.list("versions").size > 1) Choice("Version", i.list("versions").map { it.s("id") to it.s("title") }, "${Cast.version}") { Cast.version = it.toInt(); Cast.load(Cast.time) }
            Choice("Quality", qualities, Cast.quality) { Cast.quality = it; Cast.load(Cast.time) }
            Choice("Sleep", Sleep.choices, Sleep.choice) { Sleep.set(it) }
            if (Sleep.left.isNotEmpty()) Dim(Sleep.left)
            Cast.next?.let { n -> TextButton({ Cast.play(n) }, Modifier.focusRing()) { Text("Next") } }
        }
        var loud by remember { mutableFloatStateOf(Cast.volume) }
        Row(Modifier.widthIn(max = 560.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) { Text("Volume"); Slider(loud, { loud = it }, Modifier.weight(1f).semantics { contentDescription = Tr.of("Volume") }, onValueChangeFinished = { Cast.volume = loud }) }
        OutlinedButton({ close(); Cast.stop() }, Modifier.focusRing()) { Text("Stop casting") }
    }
}
