package com.drseussfreak.frontarr

import android.app.Activity
import android.app.PictureInPictureParams
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.media.MediaCodecList
import android.net.Uri
import android.util.Rational
import android.view.ViewGroup
import androidx.activity.compose.BackHandler
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.media3.common.*
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.datasource.ResolvingDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.session.MediaController
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import androidx.media3.session.SessionToken
import androidx.media3.ui.PlayerView
import kotlinx.coroutines.*
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.ConcurrentHashMap

@OptIn(UnstableApi::class)
fun sources(c: Context) = DefaultHttpDataSource.Factory().setReadTimeoutMs(30000).apply { if (Api.cookie.isNotEmpty()) setDefaultRequestProperties(mapOf("Cookie" to "frontarr=" + Api.cookie)) }

/** What this device can decode, so Plex converts only what it must. */
object Abilities {
    private val found by lazy { MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.filter { !it.isEncoder }.flatMap { it.supportedTypes.toList() }.map { it.lowercase() }.toSet() }
    private fun pick(vararg p: Pair<String, String>) = JSONArray(p.filter { it.second in found }.map { it.first })
    val video get() = pick("h264" to "video/avc", "hevc" to "video/hevc", "av1" to "video/av01", "vp9" to "video/x-vnd.on2.vp9", "mpeg4" to "video/mp4v-es", "mpeg2video" to "video/mpeg2")
    val audio get() = pick("aac" to "audio/mp4a-latm", "mp3" to "audio/mpeg", "flac" to "audio/flac", "opus" to "audio/opus", "vorbis" to "audio/vorbis", "ac3" to "audio/ac3", "eac3" to "audio/eac3", "dca" to "audio/vnd.dts", "alac" to "audio/alac").put("pcm").also { a -> passed.forEach { if ((0 until a.length()).none { i -> a.optString(i) == it }) a.put(it) } }
    /** Formats the receiver on HDMI takes untouched; read when a film starts. */
    @Volatile var passed = listOf<String>()
    val containers = JSONArray(listOf("mkv", "mp4", "mov", "m4v", "webm", "mpegts", "avi"))
}

object Sleep {
    var choice by mutableStateOf("")
    private var at = 0L
    /** "12:34 left", shown beside the picker. */
    var left by mutableStateOf("")
    fun set(v: String) { choice = v; at = v.toLongOrNull()?.let { System.currentTimeMillis() + it * 60000 } ?: 0; tick() }
    fun tick() { left = if (at > 0) clock(at - System.currentTimeMillis()) + " left" else if (choice == "end") "At the end" else "" }
    fun due(): Boolean { if (at == 0L || System.currentTimeMillis() < at) return false; set(""); Api.notice = "The sleep timer stopped this."; return true }
    fun takeEnd(): Boolean { if (choice != "end") return false; set(""); return true }
    /** "After this one": the sound fades over its last ten seconds. */
    fun endNear(leftMs: Long): Boolean { if (choice != "end" || leftMs > 10000) return false; set(""); Api.notice = "The sleep timer stopped this."; return true }
    val choices = listOf("" to "Off", "15" to "In 15 minutes", "30" to "In 30 minutes", "45" to "In 45 minutes", "60" to "In 1 hour", "90" to "In 90 minutes", "end" to "After this one")
}

/** Turns the sound down over ten seconds, then pauses. */
private val fading = mutableSetOf<Player>()
fun fade(p: Player, scope: CoroutineScope, then: () -> Unit = {}) {
    if (!p.isPlaying || !fading.add(p)) return
    val v = p.volume
    scope.launch {
        for (k in 1..40) { delay(250); p.volume = maxOf(0f, v * (1 - k / 40f)) }
        p.pause(); p.volume = v; fading.remove(p); then()
    }
}

/** Bedtime for a child of the Plex Home: the server says how many seconds away
 *  it is; five minutes before, a warning, and at the start the player stops. */
object Bed {
    @Volatile private var at = 0L
    @Volatile private var warned = false
    fun from(o: JSONObject?) {
        if (o == null || !o.has("bedtimeIn")) { at = 0; return }
        val t = System.currentTimeMillis() + o.optLong("bedtimeIn") * 1000
        if (Math.abs(t - at) > 5000) { at = t; warned = false }
    }
    /** 0 to stop now, minutes to warn, or null. */
    fun check(): Int? {
        if (at == 0L) return null
        val left = at - System.currentTimeMillis()
        if (left <= 0) { at = 0; return 0 }
        if (left <= 300000 && !warned) { warned = true; return maxOf(1, Math.round(left / 60000.0).toInt()) }
        return null
    }
}

/** How many have played by themselves in a row with nobody touching the
 *  screen or a key. Customize → Playing on the web sets when to ask. */
object Idle {
    var run = 0
    fun after(): Int { val v = Api.settings.opt("stillWatching"); return if (v == "off") 0 else (v as? Number)?.toInt() ?: v?.toString()?.toIntOrNull() ?: 3 }
}

/** from: the playlist or collection it's played from, so what comes next is worked out there. */
data class Play(val key: String, val at: Long = 0, val queue: List<Card> = listOf(), val channel: JSONObject? = null, val fresh: Boolean = false, val from: Int = 0)

@OptIn(UnstableApi::class)
class Video(val context: Context, first: Play, val close: () -> Unit) {
    val player: ExoPlayer = ExoPlayer.Builder(context, Shifted(context)).setSeekBackIncrementMs(10000).setSeekForwardIncrementMs(30000)
        .setAudioAttributes(AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(C.AUDIO_CONTENT_TYPE_MOVIE).build(), true).setHandleAudioBecomingNoisy(true).build()
    private val scope = MainScope()
    var info by mutableStateOf<JSONObject?>(null)
    var title by mutableStateOf("")
    var message by mutableStateOf<String?>("Starting…")
    var skip by mutableStateOf<JSONObject?>(null)
    var upNext by mutableStateOf<Card?>(null)
    var countdown by mutableIntStateOf(0)
    /** "Still watching?" is asked instead of Up next. */
    var asking by mutableStateOf(false)
    var quality by mutableStateOf(Api.settings.s("quality"))
    var version by mutableIntStateOf(0)
    var key = first.key; private set
    private var queue = first.queue
    private val from = first.from
    private val channel = first.channel
    private var live = ""
    private var base = 0L // where a converted stream begins
    private var session = newSession()
    private var ownSubtitles = true // the player shows the file's subtitles itself
    private var chosen = false
    private var ended = false
    /** The downloaded copy, played instead of asking Plex. */
    var local by mutableStateOf(if (first.channel == null) Downloads.ready(first.key) else null)
    private var job: Job? = null
    private var count: Job? = null
    /** The film's frames a second, once known, for matching the screen. */
    var fps by mutableFloatStateOf(0f)
    var soundLate by mutableIntStateOf(0)
    var subsLate by mutableIntStateOf(0)
    /** Plex's small picture of the moment under the finger, while scrubbing. */
    var scrub by mutableStateOf<Long?>(null)
    fun picture(at: Long): String? = info?.s("previews")?.takeIf { it.isNotEmpty() && local == null }?.let { Api.url(it + (base + at) / 2000 * 2000) }
    val scrubber = object : androidx.media3.ui.TimeBar.OnScrubListener {
        override fun onScrubStart(b: androidx.media3.ui.TimeBar, at: Long) { scrub = at }
        override fun onScrubMove(b: androidx.media3.ui.TimeBar, at: Long) { scrub = at }
        override fun onScrubStop(b: androidx.media3.ui.TimeBar, at: Long, off: Boolean) { scrub = null }
    }
    val isLive get() = channel != null
    val now get() = base + maxOf(0, player.currentPosition)
    val direct get() = info?.optBoolean("direct") == true

    init {
        Abilities.passed = PlayerMore.passthrough(context); PlayerMore.begin(context); soundLate = PlayerMore.soundDelay
        player.addListener(object : Player.Listener {
            override fun onVideoSizeChanged(s: VideoSize) { player.videoFormat?.frameRate?.let { if (it > 0) fps = it } }
            override fun onPlaybackStateChanged(s: Int) { if (s == Player.STATE_READY) message = null; if (s == Player.STATE_ENDED) finished() }
            override fun onPlayerError(e: PlaybackException) {
                // A file the device claimed to open but can't: let Plex convert it.
                if (local != null) message = "This download couldn’t be played on this phone. Play it with a connection instead."
                else if (PlayOn.cutOff(e)) message = "Frontarr couldn’t be reached. Press play once you’re connected; it goes on from here."
                else if (direct && quality.isEmpty()) { quality = "1080"; load(now) } else message = "This video couldn’t be played. Try a lower quality."
            }
            override fun onTracksChanged(t: Tracks) { if (!chosen && direct && t.groups.isNotEmpty()) { chosen = true; choosePlexTracks(t) } }
            override fun onPositionDiscontinuity(a: Player.PositionInfo, b: Player.PositionInfo, reason: Int) { if (reason == Player.DISCONTINUITY_REASON_SEEK && info != null && !player.isPlaying && !player.playWhenReady) report("paused") }
            override fun onIsPlayingChanged(p: Boolean) { if (info != null && player.playbackState == Player.STATE_READY) report(if (p) "playing" else "paused") }
        })
        Together.video = this
        load(Downloads.startAt(first.key, first.at, first.fresh))
        scope.launch {
            var n = 0
            while (true) {
                delay(1000)
                val t = now
                skip = info?.list("markers")?.firstOrNull { it.s("type") in listOf("intro", "credits") && t >= it.optLong("startTimeOffset") && t < it.optLong("endTimeOffset") - 1000 }
                if (PlayOn.lost && local == null && message == null && player.playbackState == Player.STATE_BUFFERING) message = "The connection was lost. Trying again…"
                if (++n % 10 == 0 && info != null && message == null) report(if (player.isPlaying) "playing" else "paused")
                Sleep.tick()
                if (!player.isPlaying) continue
                if (Sleep.due() || channel == null && player.duration != C.TIME_UNSET && Sleep.endNear(player.duration - player.currentPosition)) fade(player, scope)
                when (val b = Bed.check()) { null -> {}; 0 -> fade(player, scope) { end(); Api.notice = "It’s bedtime now. Good night!" }; else -> Api.notice = "Bedtime in $b minutes." }
            }
        }
    }

    fun load(at: Long) {
        job?.cancel()
        message = "Starting…"
        job = scope.launch {
            try {
                val path: String
                val d = local
                if (d != null) {
                    info = JSONObject(d.optJSONObject("info").toString()).put("direct", true); path = d.s("file")
                    title = if (d.s("show").isEmpty()) d.s("title") else d.s("show") + " · S" + d.optInt("season") + " E" + d.optInt("episode") + " · " + d.s("title")
                } else if (channel != null) {
                    val r = Api.post("tune", "dvr" to channel.s("dvr"), "channel" to channel.s("id"), "session" to session, "quality" to quality, "live" to live)
                    live = r.s("live"); path = r.s("url"); Bed.from(r); title = channel.s("number") + " " + channel.s("name"); info = JSONObject()
                } else {
                    val i = Api.post("play/$key", "session" to session, "quality" to quality, "offset" to at / 1000, "version" to version, "from" to from, "containers" to Abilities.containers, "video" to Abilities.video, "audio" to Abilities.audio, "subtitles" to ownSubtitles, "text" to true)
                    info = i; path = i.s("url"); Bed.from(i)
                    title = if (i.s("show").isEmpty()) i.s("title") else i.s("show") + " · S" + i.optInt("season") + " E" + i.optInt("episode") + " · " + i.s("title")
                }
                base = if (direct || channel != null) 0 else at
                chosen = false
                PlayerMore.subBase = base
                // Subtitles in a file beside the film: the app draws them, so Plex needn't convert the picture.
                val words = if (d == null && channel == null) info?.optJSONObject("text")?.let { t -> try { PlayerMore.subtitleFile(context, key, t) } catch (e: java.io.IOException) { Api.notice = "The subtitles couldn’t be read: " + e.message; null } } else null
                player.trackSelectionParameters = player.trackSelectionParameters.buildUpon().clearOverrides().setTrackTypeDisabled(C.TRACK_TYPE_TEXT, false).build()
                val item = MediaItem.Builder().setUri(if (d != null) Uri.fromFile(java.io.File(path)) else Uri.parse(Api.url(path))).setMediaMetadata(MediaMetadata.Builder().setTitle(title).build()).apply { if (!direct) setMimeType(MimeTypes.APPLICATION_M3U8); if (words != null) setSubtitleConfigurations(listOf(words)) }.build()
                val src = (if (d != null) DefaultMediaSourceFactory(context) else DefaultMediaSourceFactory(androidx.media3.datasource.DefaultDataSource.Factory(context, PlayOn.sources(context))).setLoadErrorHandlingPolicy(PlayOn.patience)).createMediaSource(item)
                if (direct) player.setMediaSource(src, at) else player.setMediaSource(src)
                player.prepare()
                player.play()
                // Plex may list the whole film instead of what's left of it.
                if (base > 0) scope.launch { withTimeoutOrNull(30000) { while (player.duration == C.TIME_UNSET) delay(100) }; if (player.duration != C.TIME_UNSET && player.duration > i(info, "duration") - at + 60000) { base = 0; PlayerMore.subBase = 0; player.seekTo(at) } }
            } catch (e: java.io.IOException) { message = e.message }
        }
    }
    private fun i(o: JSONObject?, k: String) = o?.optLong(k) ?: 0

    /** A file played as it is starts with the tracks chosen in Plex. */
    private fun choosePlexTracks(t: Tracks) {
        val p = player.trackSelectionParameters.buildUpon()
        fun pick(type: Int, list: List<JSONObject>): Boolean {
            val g = t.groups.filter { it.type == type }; val n = list.indexOfFirst { it.optBoolean("selected") }
            if (n < 0 || n >= g.size) return n < 0
            p.setOverrideForType(TrackSelectionOverride(g[n].mediaTrackGroup, 0)); return true
        }
        pick(C.TRACK_TYPE_AUDIO, info!!.list("audio"))
        val subs = info!!.list("subtitles")
        val beside = t.groups.lastOrNull { it.type == C.TRACK_TYPE_TEXT }
        if (info!!.has("text") && beside != null) p.setOverrideForType(TrackSelectionOverride(beside.mediaTrackGroup, 0))
        else if (subs.none { it.optBoolean("selected") }) p.setTrackTypeDisabled(C.TRACK_TYPE_TEXT, true)
        else if (!pick(C.TRACK_TYPE_TEXT, subs)) { if (local != null) p.setTrackTypeDisabled(C.TRACK_TYPE_TEXT, true) else { ownSubtitles = false; return load(now) } } // they're in a file beside the video
        player.trackSelectionParameters = p.build()
    }
    fun choose(kind: String, id: Int) {
        val list = info!!.list(kind); val part = info!!.optLong("part"); val at = now
        val apply = {
            val type = if (kind == "audio") C.TRACK_TYPE_AUDIO else C.TRACK_TYPE_TEXT
            val g = player.currentTracks.groups.filter { it.type == type }; val n = list.indexOfFirst { it.optInt("id") == id }
            list.forEach { it.put("selected", it.optInt("id") == id) }
            info = info!!.copy()
            if (direct && (id == 0 || n < g.size && !(kind == "subtitles" && info!!.has("text")))) player.trackSelectionParameters = player.trackSelectionParameters.buildUpon().setTrackTypeDisabled(type, id == 0).apply { if (id != 0) setOverrideForType(TrackSelectionOverride(g[n].mediaTrackGroup, 0)) }.build()
            else if (local == null) { if (kind == "subtitles") ownSubtitles = id == 0; load(at) }
        }
        // A download has only the tracks inside its file; Plex hears of the choice when it can.
        if (local != null) { apply(); Api.scope.launch { runCatching { Api.post("tracks", "key" to key, "part" to part, kind to id) } } }
        else Api.run(apply) { Api.post("tracks", "key" to key, "part" to part, kind to id) }
    }

    fun go(t: Long) { if (t < base) load(t) else player.seekTo(t - base) }
    val next: Card? get() = queue.firstOrNull() ?: info?.optJSONObject("next")?.card() ?: Downloads.after(key)
    fun skipNow() { val s = skip ?: return; val n = next; if (s.s("type") == "credits" && n != null) start(n) else go(s.optLong("endTimeOffset")) }
    private fun finished() {
        val n = next
        if (Sleep.takeEnd() || channel != null || n == null || !Api.settings.optBoolean("autoplay", true)) return end()
        // Nobody has touched anything for a while: ask, and stop if there's no answer in a minute.
        val after = Idle.after(); Idle.run++
        asking = after > 0 && Idle.run >= after
        upNext = n; countdown = if (asking) 60 else 8
        count = scope.launch { while (countdown > 0) { delay(1000); countdown-- }; if (asking) { Idle.run = 0; end() } else start(n) }
    }
    fun keepWatching() { Idle.run = 0; upNext?.let(::start) }
    fun start(c: Card) {
        count?.cancel(); report("stopped")
        val queued = queue.firstOrNull() == c
        if (queued) queue = queue.drop(1)
        upNext = null; asking = false; info = null; skip = null; key = c.key; version = 0; session = newSession(); ownSubtitles = true; PlayerMore.subDelay = 0; subsLate = 0; local = Downloads.ready(c.key)
        load(if (queued) 0 else Downloads.startAt(c.key, c.offset, false))
    }
    private fun report(state: String) {
        val i = info ?: return
        if (state == "playing") Lock.used(true)
        val t = now; val k = key
        val b = obj("key" to k, "live" to live, "session" to session, "state" to state, "time" to t, "duration" to i.optLong("duration"))
        // A downloaded title keeps its place here too, and sends it again later when Plex can't be reached now.
        if (local != null) Downloads.played(k, t, i.optLong("duration"))
        Api.scope.launch { if (runCatching { Api.post("progress", b) }.isSuccess) Downloads.sent(k, t) }
    }
    fun end() { if (ended) return; release(); close() }
    /** The same, from here, for a Chromecast to carry on with. */
    fun here() = Play(key, now, queue, from = from)
    fun release() {
        if (ended) return
        ended = true
        if (Together.video === this) Together.video = null
        report("stopped")
        scope.cancel()
        player.release()
        Api.scope.launch { delay(700); Api.changes++ }
    }
}

@OptIn(UnstableApi::class)
@Composable
fun VideoPage(p: Play, close: () -> Unit) {
    val context = LocalContext.current
    val activity = context as Activity
    val v = remember(p) { Video(context, p, close) }
    var bars by remember { mutableStateOf(true) }
    val small = (activity as MainActivity).small
    DisposableEffect(p) {
        val w = WindowCompat.getInsetsController(activity.window, activity.window.decorView)
        w.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        w.hide(WindowInsetsCompat.Type.systemBars())
        activity.leaving = { if (v.player.isPlaying) runCatching { activity.enterPictureInPictureMode(PictureInPictureParams.Builder().setAspectRatio(v.player.videoSize.let { s -> if (s.width > 0 && s.height > 0 && s.width.toFloat() / s.height in 0.45f..2.35f) Rational(s.width, s.height) else Rational(16, 9) }).build()) } }
        activity.hidden = { v.player.pause() }
        Keys.video = v
        onDispose { Keys.video = null; Keys.view = null; activity.leaving = null; activity.hidden = null; w.show(WindowInsetsCompat.Type.systemBars()); PlayerMore.restoreRate(activity); v.release() }
    }
    LaunchedEffect(v.fps) { PlayerMore.matchRate(activity, v.fps, activity.isTv) }
    // A Chromecast was chosen: it carries on from here.
    LaunchedEffect(Cast.on) { if (Cast.on && p.channel == null) { val h = v.here(); v.end(); Cast.start(h) } }
    var view by remember { mutableStateOf<PlayerView?>(null) }
    BackHandler { if (bars && v.message == null && activity.isTv) view?.hideController() else v.end() }
    Box(Modifier.fillMaxSize().background(Color.Black)) {
        AndroidView({ c -> PlayerView(c).apply { layoutParams = ViewGroup.LayoutParams(-1, -1); player = v.player; keepScreenOn = true; setShowSubtitleButton(false); controllerAutoShow = true; setControllerVisibilityListener(PlayerView.ControllerVisibilityListener { bars = it == android.view.View.VISIBLE }); view = this; Keys.view = this; findViewById<androidx.media3.ui.DefaultTimeBar>(androidx.media3.ui.R.id.exo_progress)?.addListener(v.scrubber); if (v.isLive) PlayerMore.channel(this); requestFocus() } }, Modifier.fillMaxSize(), update = { Api.settings.optJSONObject("subs"); PlayerMore.look(it) })
        if (!small) {
            v.message?.let { Text(it, Modifier.align(Alignment.Center).background(Color(0xcc000000), MaterialTheme.shapes.medium).padding(16.dp), color = Color.White) }
            if (bars || v.message != null) BoxWithConstraints(Modifier.fillMaxWidth().background(Color(0x99000000)).windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal)).padding(8.dp)) {
                val buttons: @Composable RowScope.() -> Unit = {
                    val i = v.info
                    if (i != null) {
                        if (p.channel == null) CastButton(Color.White)
                        fun tracks(k: String) = i.list(k).map { it.s("id") to it.s("title") }
                        fun now(k: String) = i.list(k).firstOrNull { it.optBoolean("selected") }?.s("id") ?: "0"
                        TogetherButtons(v)
                        if (i.list("audio").size > 1) Choice("Sound", tracks("audio"), now("audio"), Color.White) { v.choose("audio", it.toInt()) }
                        if (i.list("subtitles").isNotEmpty()) Choice("Subtitles", listOf("0" to "None") + tracks("subtitles"), now("subtitles"), Color.White) { v.choose("subtitles", it.toInt()) }
                        if (i.list("chapters").size > 1) Choice("Chapters", i.list("chapters").map { it.s("start") to clock(it.optLong("start")) + "  " + it.s("title") }, "", Color.White) { v.go(it.toLong()) }
                        if (i.list("versions").size > 1 && v.local == null) Choice("Version", i.list("versions").map { it.s("id") to it.s("title") }, "${v.version}", Color.White) { v.version = it.toInt(); v.load(v.now) }
                        if (v.local == null) Choice("Quality", qualities, v.quality, Color.White) { v.quality = it; v.load(v.now) }
                        Choice("Subtitle timing", PlayerMore.subDelays, "${v.subsLate}", Color.White) { v.subsLate = it.toInt(); PlayerMore.subDelay = v.subsLate }
                        Choice("Sound timing", PlayerMore.soundDelays, "${v.soundLate}", Color.White) { v.soundLate = it.toInt(); PlayerMore.keepSound(context, v.soundLate) }
                        Choice("Options", PlayerMore.options, "", Color.White) { PlayerMore.pick(it, activity.isTv) }
                        Choice("Sleep", Sleep.choices, Sleep.choice, Color.White) { Sleep.set(it) }
                        if (Sleep.left.isNotEmpty()) Text(Sleep.left, color = Color(0xccffffff), modifier = Modifier.padding(end = 8.dp))
                        v.next?.let { n -> TextButton({ v.start(n) }, Modifier.focusRing()) { Text("Next", color = Color.White) } }
                    }
                }
                val top: @Composable RowScope.() -> Unit = {
                    TextButton({ v.end() }, Modifier.focusRing()) { Text("Close", color = Color.White) }
                    Name(v.title, Modifier.weight(1f).padding(horizontal = 8.dp), Color.White, maxLines = 1)
                }
                // A narrow screen has no room for the title and the buttons in one row.
                if (maxWidth < 640.dp) Column { Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { top() }; Row(Modifier.horizontalScroll(rememberScrollState()), verticalAlignment = Alignment.CenterVertically) { buttons() } }
                else Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { top(); buttons() }
            }
            v.scrub?.let { at -> v.picture(at)?.let { u -> ScrubPicture(u, Modifier.align(Alignment.BottomCenter).padding(bottom = 110.dp)) } }
            Box(Modifier.align(Alignment.BottomEnd).padding(24.dp).padding(bottom = 90.dp)) {
                val n = v.upNext; val s = v.skip
                if (n != null) Surface(shape = MaterialTheme.shapes.large) { Column(Modifier.padding(18.dp), Arrangement.spacedBy(10.dp)) {
                    Text(if (v.asking) "Still watching?" else "Up next", style = MaterialTheme.typography.titleMedium)
                    Text((if (v.asking) "Next: " else "") + if (n.type == "episode") n.show + " · " + n.detail else n.title)
                    if (v.asking) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Button({ v.keepWatching() }, Modifier.focusRing()) { Text("Keep watching") }; OutlinedButton({ v.end() }, Modifier.focusRing()) { Text("Stop") } }
                        Text("Stops in ${v.countdown} s if nobody answers.", style = MaterialTheme.typography.bodySmall)
                    } else Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Button({ v.start(n) }, Modifier.focusRing()) { Text("Play now (${v.countdown})") }; OutlinedButton({ v.end() }, Modifier.focusRing()) { Text("Stop here") } }
                } }
                else if (s != null) Button({ v.skipNow() }, Modifier.focusRing()) { Text(if (s.s("type") == "intro") "Skip intro" else if (v.next != null) "Next episode" else "Skip credits") }
            }
        }
    }
}
val qualities = listOf("" to "Original", "1080" to "1080p, 8 Mbps", "720" to "720p, 4 Mbps", "480" to "480p, 1.5 Mbps")

// ---- music and audiobooks: a service, so they play on with the screen off ----

@OptIn(UnstableApi::class)
class SoundService : MediaSessionService() {
    private var session: MediaSession? = null
    private val scope = MainScope()
    private val info = ConcurrentHashMap<String, JSONObject>()
    private var current = ""

    override fun onCreate() {
        super.onCreate()
        if (Api.server.isEmpty()) Api.open(this)
        // Tracks are named by key; the address is asked for when one is opened.
        val src = ResolvingDataSource.Factory(PlayOn.sources(this)) { d: DataSpec ->
            if (d.uri.scheme != "frontarr") d else {
                val k = d.uri.lastPathSegment!!
                Shelf.parts[k]?.let { return@Factory d.buildUpon().setUri(Uri.parse(Api.url("/api/abs/audio/${it.item}/${it.ino}"))).build() }
                val i = info.getOrPut(k) { val s = newSession(); (Api.ask("POST", "listen/$k", body = obj("session" to s, "quality" to Api.settings.s("musicQuality"))) as JSONObject).put("session", s) }
                Bed.from(i)
                d.buildUpon().setUri(Uri.parse(Api.url(i.s("url")))).build()
            }
        }
        val p = ExoPlayer.Builder(this).setMediaSourceFactory(DefaultMediaSourceFactory(src).setLoadErrorHandlingPolicy(PlayOn.patience)).setSeekBackIncrementMs(15000).setSeekForwardIncrementMs(30000).setWakeMode(C.WAKE_MODE_NETWORK)
            .setAudioAttributes(AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(C.AUDIO_CONTENT_TYPE_MUSIC).build(), true).setHandleAudioBecomingNoisy(true).build()
        p.addListener(object : Player.Listener {
            override fun onMediaItemTransition(m: MediaItem?, reason: Int) { if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO && Sleep.takeEnd()) p.pause(); if (current.isNotEmpty() && current != m?.mediaId && !Shelf.same(current, m?.mediaId)) report(current, "stopped", -1, 0); current = m?.mediaId ?: ""; level(p) }
            override fun onPlaybackStateChanged(s: Int) { if (s == Player.STATE_ENDED) Shelf.parts[current]?.let { Shelf.tell(it, "finished", it.total) } }
            override fun onIsPlayingChanged(on: Boolean) { level(p); if (on) Shelf.parts[current]?.let { Bed.from(it.bed) }; if (p.playbackState == Player.STATE_ENDED && Shelf.parts.containsKey(current)) return; report(current, if (on) "playing" else "paused", p.currentPosition, p.duration) }
            override fun onPlayerError(e: PlaybackException) { if (PlayOn.cutOff(e)) Api.notice = "Frontarr couldn’t be reached, so the music stopped." else { info.remove(current); Api.notice = "That couldn’t be played." } }
        })
        session = MediaSession.Builder(this, p).setCallback(asked).setSessionActivity(android.app.PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), android.app.PendingIntent.FLAG_IMMUTABLE)).build()
        scope.launch {
            var n = 0
            while (true) {
                delay(1000); Sleep.tick()
                if (!p.isPlaying) continue
                if (++n % 10 == 0) report(current, "playing", p.currentPosition, p.duration)
                if (Sleep.due()) fade(p, scope)
                when (val b = Bed.check()) { null -> {}; 0 -> fade(p, scope) { p.stop(); Api.notice = "It’s bedtime now. Good night!" }; else -> Api.notice = "Bedtime in $b minutes." }
            }
        }
    }
    /** Every song as loud as the next, when that is chosen and Plex has measured it. */
    private fun level(p: Player) { if (p !in fading) p.volume = PlayerMore.evenVolume(info[current]?.optJSONObject("loudness"), Api.settings.s("evenMusic")) }
    /** "Play … on Frontarr", said to Google Assistant or in a car: music and books by name. */
    private val asked = object : MediaSession.Callback {
        override fun onAddMediaItems(s: MediaSession, c: MediaSession.ControllerInfo, l: MutableList<MediaItem>): com.google.common.util.concurrent.ListenableFuture<MutableList<MediaItem>> {
            val q = l.firstOrNull { it.localConfiguration == null }?.requestMetadata?.searchQuery?.trim()?.take(200)
            if (q.isNullOrEmpty()) return super.onAddMediaItems(s, c, l)
            val f = com.google.common.util.concurrent.SettableFuture.create<MutableList<MediaItem>>()
            scope.launch { try { f.set(Sound.named(q).toMutableList()) } catch (e: Exception) { f.setException(e) } }
            return f
        }
    }
    private val places = HashMap<String, Long>()
    private fun report(key: String, state: String, at: Long, duration: Long) {
        if (at >= 0) places[key] = at
        Shelf.parts[key]?.let { return Shelf.tell(it, state, it.start + (places[key] ?: 0)) }
        val i = info[key] ?: return
        val b = obj("key" to key, "session" to i.s("session"), "state" to state, "time" to (places[key] ?: 0), "duration" to if (duration > 0) duration else i.optLong("duration"))
        Api.scope.launch { runCatching { Api.post("progress", b) } }
    }
    override fun onGetSession(c: MediaSession.ControllerInfo) = session
    override fun onTaskRemoved(i: Intent?) { if (session?.player?.isPlaying != true) stopSelf() }
    override fun onDestroy() { session?.run { if (current.isNotEmpty()) report(current, "stopped", player.currentPosition, player.duration); player.release(); release() }; scope.cancel(); super.onDestroy() }
}

object Sound {
    var controller: MediaController? = null
    var title by mutableStateOf(""); var artist by mutableStateOf(""); var art by mutableStateOf("")
    var playing by mutableStateOf(false); var time by mutableLongStateOf(0); var duration by mutableLongStateOf(0)
    var queue by mutableStateOf(listOf<MediaItem>()); var index by mutableIntStateOf(0)
    var speed by mutableFloatStateOf(1f)
    fun connect(c: Context) {
        if (controller != null) return
        val f = MediaController.Builder(c.applicationContext, SessionToken(c.applicationContext, ComponentName(c, SoundService::class.java))).buildAsync()
        f.addListener({
            val m = runCatching { f.get() }.getOrNull() ?: return@addListener
            controller = m
            m.addListener(object : Player.Listener { override fun onEvents(p: Player, e: Player.Events) = read(m, e.contains(Player.EVENT_TIMELINE_CHANGED)) })
            read(m)
            Api.scope.launch { while (true) { delay(1000); if (m.isPlaying) time = m.currentPosition } }
        }, c.mainExecutor)
    }
    private fun read(m: MediaController, all: Boolean = true) {
        title = m.mediaMetadata.title?.toString() ?: ""; artist = m.mediaMetadata.artist?.toString() ?: ""; art = m.mediaMetadata.artworkUri?.toString() ?: ""
        playing = m.isPlaying; time = m.currentPosition; duration = maxOf(0, m.duration); index = m.currentMediaItemIndex; speed = m.playbackParameters.speed
        if (all) queue = (0 until m.mediaItemCount).map { m.getMediaItemAt(it) }
    }
    private fun item(c: Card) = MediaItem.Builder().setMediaId(c.key).setUri("frontarr://track/" + c.key).setMediaMetadata(MediaMetadata.Builder().setTitle(c.title).setArtist(c.show).setArtworkUri(Api.image(c.picture)?.let(Uri::parse)).build()).build()
    /** The songs of what goes by that name. Not while Frontarr is locked, or before someone has said who is watching. */
    suspend fun named(q: String): List<MediaItem> {
        if (Api.me == null) reload()
        if (Lock.shut || Api.me?.optBoolean("signedIn") != true || Api.device.optBoolean("pick") && !Api.opened) throw Failure("Open Frontarr first.")
        val c = Door.best(Api.get("search", "q" to q).cards("cards").filter { it.isSound }, q) ?: throw Failure("Nothing in your library is called that.")
        return (if (c.type == "track") listOf(c) else Api.get("title/${c.key}").cards("tracks")).map(::item)
    }
    fun play(l: List<Card>, at: Int = 0, fresh: Boolean = false) {
        val t = l.filter { it.type == "track" }; val m = controller
        if (at !in t.indices || m == null) return
        Api.run {
            // Only books carry on from where they were.
            val i = if (fresh) null else Api.post("listen/" + t[at].key, "session" to newSession())
            m.setMediaItems(t.map(::item), at, if (i?.optBoolean("audiobook") == true) i.optLong("offset") else 0)
            m.prepare(); m.play()
        }
    }
    /** An Audiobookshelf book or episode: its files are the queue. */
    fun shelf(cards: List<Card>, at: Int, from: Long) { val m = controller ?: return; m.setMediaItems(cards.map(::item), at, from); m.prepare(); m.play() }
    fun add(l: List<Card>, next: Boolean) {
        val m = controller ?: return; val t = l.filter { it.type == "track" }
        if (m.mediaItemCount == 0) return play(t)
        m.addMediaItems(if (next) m.currentMediaItemIndex + 1 else m.mediaItemCount, t.map(::item))
        Api.notice = if (next) "Plays next." else "Added to the queue."
    }
    fun stop() { controller?.run { stop(); clearMediaItems() } }
}
