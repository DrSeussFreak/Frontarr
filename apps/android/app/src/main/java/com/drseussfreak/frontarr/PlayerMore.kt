package com.drseussfreak.frontarr

import android.app.Activity
import android.content.Context
import android.media.AudioDeviceInfo
import android.media.AudioFormat
import android.media.AudioManager
import android.os.Looper
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MimeTypes
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ForwardingRenderer
import androidx.media3.exoplayer.Renderer
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.audio.ForwardingAudioSink
import androidx.media3.exoplayer.text.TextOutput
import androidx.media3.ui.CaptionStyleCompat
import androidx.media3.ui.PlayerView
import androidx.media3.ui.SubtitleView
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject

// The fuller player: how subtitles look, the screen's refresh rate matched to
// the film, sound passed untouched to a receiver, even loudness and lyrics.
// The choices are kept with the account, so they are the same on the web.

/** Sound and subtitles, each earlier or later than the picture. */
@OptIn(UnstableApi::class)
class Shifted(c: Context) : DefaultRenderersFactory(c) {
    override fun buildAudioSink(c: Context, f: Boolean, p: Boolean): AudioSink? {
        val sink = super.buildAudioSink(c, f, p) ?: return null
        // The picture follows the sound's clock: a clock running ahead makes the sound late.
        return object : ForwardingAudioSink(sink) {
            override fun getCurrentPositionUs(ended: Boolean): Long { val t = super.getCurrentPositionUs(ended); return if (t == AudioSink.CURRENT_POSITION_NOT_SET) t else t + PlayerMore.soundDelay * 1000L }
        }
    }
    override fun buildTextRenderers(c: Context, o: TextOutput, l: Looper, mode: Int, out: ArrayList<Renderer>) {
        val own = ArrayList<Renderer>(); super.buildTextRenderers(c, o, l, mode, own)
        own.forEach { out.add(object : ForwardingRenderer(it) { override fun render(at: Long, real: Long) = super.render(at + PlayerMore.subBase * 1000L - PlayerMore.subDelay * 1000L, real) }) }
    }
}

object PlayerMore {
    /** Milliseconds; plus is later. The sound's belongs to this device (its speakers), the subtitles' to this film. */
    @Volatile var soundDelay = 0
    @Volatile var subDelay = 0
    /** Where a converted stream begins in the film, for subtitles that come as their own file. */
    @Volatile var subBase = 0L
    /** The film's own subtitle file, kept for as long as it plays. */
    suspend fun subtitleFile(c: Context, key: String, t: JSONObject): MediaItem.SubtitleConfiguration {
        val d = Api.get("text/$key/" + t.optLong("id"))
        val f = java.io.File(c.cacheDir, "subtitles"); withContext(Dispatchers.IO) { f.writeText(d.s("text")) }
        return MediaItem.SubtitleConfiguration.Builder(android.net.Uri.fromFile(f)).setMimeType(when (d.s("codec")) { "ass", "ssa" -> MimeTypes.TEXT_SSA; "vtt", "webvtt" -> MimeTypes.TEXT_VTT; else -> MimeTypes.APPLICATION_SUBRIP }).setSelectionFlags(C.SELECTION_FLAG_DEFAULT).build()
    }
    private fun box(c: Context) = c.getSharedPreferences("player", Context.MODE_PRIVATE)
    fun begin(c: Context) { soundDelay = box(c).getInt("soundDelay", 0); subDelay = 0 }
    fun keepSound(c: Context, ms: Int) { soundDelay = ms; box(c).edit().putInt("soundDelay", ms).apply() }
    val soundDelays = listOf(-500, -300, -200, -150, -100, -50, 0, 50, 100, 150, 200, 300, 500).map { "$it" to late(it, "ms") }
    val subDelays = listOf(-10000, -5000, -3000, -2000, -1500, -1000, -500, -250, 0, 250, 500, 1000, 1500, 2000, 3000, 5000, 10000).map { "$it" to if (it == 0) "On time" else late(it, "s") }
    private fun late(ms: Int, unit: String) = if (ms == 0) "On time" else (if (unit == "s") "${Math.abs(ms) / 1000.0} s" else "${Math.abs(ms)} ms") + if (ms > 0) " later" else " earlier"

    private fun subs() = Api.settings.optJSONObject("subs") ?: JSONObject()
    fun sub(k: String, d: String) = subs().s(k).ifEmpty { d }
    fun keepSub(k: String, v: Any) = Api.keep("subs", subs().copy().put(k, v))

    val options = listOf("size:0.75" to "Subtitles: small", "size:1" to "Subtitles: medium", "size:1.3" to "Subtitles: large", "size:1.7" to "Subtitles: very large",
        "colour:#ffffff" to "Subtitles: white", "colour:#ffe14d" to "Subtitles: yellow", "colour:#7dffb0" to "Subtitles: green", "colour:#8fd3ff" to "Subtitles: blue",
        "back:shadow" to "Behind the words: shadow", "back:outline" to "Behind the words: outline", "back:box" to "Behind the words: dark box", "back:solid" to "Behind the words: black box",
        "place:bottom" to "Subtitles at the bottom", "place:low" to "Subtitles a little higher",
        "rate:on" to "Match the screen to the film: on", "rate:off" to "Match the screen to the film: off",
        "pass:on" to "Dolby and DTS untouched to a receiver: on", "pass:off" to "Dolby and DTS untouched to a receiver: off")
    fun pick(v: String, tv: Boolean) {
        val (k, x) = v.split(":", limit = 2)
        when (k) { "rate" -> Api.keep("matchRate", x == "on"); "pass" -> Api.keep("passthrough", x == "on"); else -> keepSub(k, x) }
        if (k == "rate" || k == "pass") Api.notice = options.first { it.first == v }.second + ". From the next film."
    }

    /** Subtitles that are words are drawn by the app, so they can be restyled. Picture subtitles stay as they are. */
    @OptIn(UnstableApi::class)
    /** A channel has no previous, next or length. Back and forward stay: they work within what has come in. */
    fun channel(view: PlayerView) {
        view.setShowPreviousButton(false); view.setShowNextButton(false)
        view.findViewById<android.view.View>(androidx.media3.ui.R.id.exo_time)?.alpha = 0f // the player itself sets whether it is there
    }

    fun look(view: PlayerView) {
        val s = view.subtitleView ?: return
        val colour = runCatching { android.graphics.Color.parseColor(sub("colour", "#ffffff")) }.getOrDefault(android.graphics.Color.WHITE)
        val back = sub("back", "shadow")
        s.setApplyEmbeddedStyles(false); s.setApplyEmbeddedFontSizes(false)
        s.setStyle(CaptionStyleCompat(colour, when (back) { "box" -> 0xaa000000.toInt(); "solid" -> android.graphics.Color.BLACK; else -> android.graphics.Color.TRANSPARENT }, android.graphics.Color.TRANSPARENT,
            when (back) { "outline" -> CaptionStyleCompat.EDGE_TYPE_OUTLINE; "box", "solid" -> CaptionStyleCompat.EDGE_TYPE_NONE; else -> CaptionStyleCompat.EDGE_TYPE_DROP_SHADOW }, android.graphics.Color.BLACK, null))
        s.setFractionalTextSize(SubtitleView.DEFAULT_TEXT_SIZE_FRACTION * (sub("size", "1").toFloatOrNull() ?: 1f))
        s.setBottomPaddingFraction(if (sub("place", "bottom") == "low") 0.2f else SubtitleView.DEFAULT_BOTTOM_PADDING_FRACTION)
    }

    /** The screen mode whose refresh rate is the film's frame rate, or a whole multiple of it (24 → 24, 48, 120; never 60). */
    fun modeFor(fps: Float, now: Triple<Int, Int, Int>, modes: List<Triple<Int, Pair<Int, Int>, Float>>): Int? {
        if (fps < 10) return null
        val fits = modes.filter { it.second == (now.second to now.third) }.filter { val r = it.third / fps; r > 0.9f && Math.abs(r - Math.round(r)) < 0.012f }
        return fits.minByOrNull { it.third }?.first?.takeIf { it != now.first }
    }
    /** On by default on a TV, where the screen can switch; phones mostly have one mode. */
    fun matchRate(a: Activity, fps: Float, tv: Boolean) {
        if (!Api.settings.optBoolean("matchRate", tv)) return
        @Suppress("DEPRECATION") val d = a.windowManager.defaultDisplay ?: return
        val m = d.mode
        val id = modeFor(fps, Triple(m.modeId, m.physicalWidth, m.physicalHeight), d.supportedModes.map { Triple(it.modeId, it.physicalWidth to it.physicalHeight, it.refreshRate) }) ?: return
        a.window.attributes = a.window.attributes.apply { preferredDisplayModeId = id }
    }
    fun restoreRate(a: Activity) { if (a.window.attributes.preferredDisplayModeId != 0) a.window.attributes = a.window.attributes.apply { preferredDisplayModeId = 0 } }

    /** Sound formats the TV or receiver on HDMI takes as they are, so Plex needn't convert them and the app needn't decode them. */
    fun passthrough(c: Context): List<String> {
        if (!Api.settings.optBoolean("passthrough", true)) return listOf()
        val am = c.getSystemService(AudioManager::class.java) ?: return listOf()
        val enc = am.getDevices(AudioManager.GET_DEVICES_OUTPUTS).filter { it.type == AudioDeviceInfo.TYPE_HDMI || it.type == AudioDeviceInfo.TYPE_HDMI_ARC || it.type == 29 /* eARC */ }.flatMap { it.encodings.toList() }.toSet()
        return buildList {
            if (AudioFormat.ENCODING_AC3 in enc) add("ac3")
            if (AudioFormat.ENCODING_E_AC3 in enc || AudioFormat.ENCODING_E_AC3_JOC in enc) add("eac3")
            if (AudioFormat.ENCODING_DTS in enc) add("dca")
            if (AudioFormat.ENCODING_DOLBY_TRUEHD in enc) add("truehd")
        }
    }

    /** How far to turn a song down so every song sounds as loud as the next, from Plex's own measurement. Never up. */
    fun evenVolume(loud: JSONObject?, mode: String): Float {
        if (loud == null || mode.isEmpty() || mode == "off") return 1f
        val db = if (mode == "album" && loud.optDouble("albumGain", 0.0) != 0.0) loud.optDouble("albumGain") else loud.optDouble("gain", 0.0)
        return if (db == 0.0 || db.isNaN()) 1f else Math.pow(10.0, db / 20).toFloat().coerceIn(0.05f, 1f)
    }

    /** LRC lyrics ("[01:02.50]words") as (milliseconds, words); plain words come back with -1. */
    fun lyrics(text: String): List<Pair<Long, String>> {
        val stamp = Regex("""^\s*\[(\d+):(\d+(?:[.:]\d+)?)\]"""); val tag = Regex("""^\s*\[[a-zA-Z#]+:.*\]\s*$""")
        val out = mutableListOf<Pair<Long, String>>()
        for (line in text.removePrefix("\uFEFF").lines()) {
            var rest = line; val at = mutableListOf<Long>()
            while (true) { val m = stamp.find(rest) ?: break; at.add(m.groupValues[1].toLong() * 60000 + (m.groupValues[2].replace(':', '.').toDouble() * 1000).toLong()); rest = rest.substring(m.range.last + 1) }
            if (at.isNotEmpty()) at.forEach { out.add(it to rest.trim()) } else if (!tag.matches(line)) out.add(-1L to line.trim())
        }
        return if (out.any { it.first >= 0 }) out.filter { it.first >= 0 }.sortedBy { it.first } else out
    }
}

val musicQualities = listOf("" to "Original quality", "320" to "320 kbps", "192" to "192 kbps", "128" to "128 kbps", "96" to "96 kbps (least data)")
val musicLoudness = listOf("off" to "Loudness as recorded", "track" to "Even loudness, song by song", "album" to "Even loudness, album by album")

/** The moment under the finger. The last picture stays until the next one has come, so it doesn't flicker. */
@Composable
fun ScrubPicture(url: String, modifier: Modifier) {
    var last by remember { mutableStateOf<String?>(null) }
    Box(modifier.width(220.dp).aspectRatio(16 / 9f).background(Color.Black)) {
        last?.let { coil.compose.AsyncImage(it, null, Modifier.fillMaxSize()) }
        coil.compose.AsyncImage(url, null, Modifier.fillMaxSize(), onSuccess = { last = url })
    }
}

/** Songs like this one, by Plex's own analysis of how the music sounds. */
fun instantMix(key: String) = Api.run {
    val d = Api.get("mix/$key"); val t = d.cards("tracks")
    if (t.isEmpty()) Api.notice = "There’s nothing to mix from here."
    else { Sound.play(t, 0, true); Api.notice = if (d.optBoolean("sonic")) "Instant mix: ${t.size} songs that sound alike." else "Instant mix: ${t.size} songs, this artist and others at random. Plex hasn’t analysed how this music sounds." }
}

/** A song's words, following the song when Plex has timed lyrics. Tap a line to go there. */
@Composable
fun LyricsLines(key: String, seek: (Long) -> Unit) {
    var lines by remember(key) { mutableStateOf<List<Pair<Long, String>>?>(null) }
    var note by remember(key) { mutableStateOf("Getting the lyrics…") }
    LaunchedEffect(key) {
        try {
            val l = Api.post("listen/$key", "session" to newSession()).optJSONObject("lyrics")
            if (l == null) note = "Plex has no lyrics for this song. Plex finds lyrics with a Plex Pass, or reads a .lrc or .txt file kept next to the song."
            else { lines = PlayerMore.lyrics(Api.get("text/$key/" + l.optLong("id")).s("text")); note = if (lines!!.isEmpty()) "The lyrics file is empty." else if (lines!![0].first < 0) "These lyrics have no timing, so they don’t follow the song." else "" }
        } catch (e: java.io.IOException) { note = e.message ?: "The lyrics couldn’t be read." }
    }
    Column(Modifier.fillMaxWidth()) {
        if (note.isNotEmpty()) Dim(note, Modifier.padding(vertical = 8.dp))
        val l = lines ?: return@Column
        val on = l.indexOfLast { it.first >= 0 && it.first <= Sound.time + 300 }
        l.forEachIndexed { i, (at, words) ->
            Text(words.ifEmpty { "♪" }, (if (at >= 0) Modifier.fillMaxWidth().focusRing().clickable(onClickLabel = "Go to this line") { seek(at) } else Modifier.fillMaxWidth()).padding(8.dp, 7.dp),
                fontWeight = if (i == on) FontWeight.Bold else FontWeight.Normal, color = if (i == on || at < 0) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                style = if (i == on) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyLarge)
        }
    }
}
