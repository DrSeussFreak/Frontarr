package com.drseussfreak.frontarr

import android.app.UiModeManager
import android.content.ContentProvider
import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.database.Cursor
import android.graphics.Bitmap
import android.graphics.Canvas
import android.media.tv.TvContract
import android.net.Uri
import android.os.ParcelFileDescriptor
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import okhttp3.Request
import org.json.JSONObject
import java.io.File

// Google TV and Fire TV: the same app, laid out for a screen across the room
// and worked with a remote. It also puts rows on the TV's own home screen:
// what you were watching and what comes next ("Watch Next" / "Continue
// watching"), and a Frontarr row. Fire TV has no such rows for other apps.

object Tv {
    /** This is a television (or, in a test build, a phone pretending to be one). */
    var on by mutableStateOf(false)

    fun look(c: Context, pretend: Boolean = false) {
        val pm = c.packageManager
        on = pretend || pm.hasSystemFeature("android.software.leanback") || pm.hasSystemFeature("amazon.hardware.fire_tv") ||
            (c.getSystemService(Context.UI_MODE_SERVICE) as? UiModeManager)?.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION
    }

    /** A title or a film to open, asked for from the TV's home screen. */
    var open by mutableStateOf<Asked?>(null)
    class Asked(val play: Boolean, val key: String, val at: Long, val name: String)

    /** Reads "frontarr-tv://title/123" or ".../play/123" from the intent that started the app. */
    fun from(i: Intent?) {
        val u = i?.data ?: return
        if (u.scheme != SCHEME) return
        val key = u.lastPathSegment ?: return
        if (u.host == "play" || u.host == "title") open = Asked(u.host == "play", key, u.getQueryParameter("at")?.toLongOrNull() ?: 0, u.getQueryParameter("n") ?: "")
        i.data = null
    }
    const val SCHEME = "frontarr-tv"
    fun link(c: Context, what: String, key: String, at: Long = 0, name: String = ""): String = Intent(c, MainActivity::class.java).setAction(Intent.ACTION_VIEW).setData(Uri.parse("$SCHEME://$what/$key").buildUpon().appendQueryParameter("at", "$at").appendQueryParameter("n", name).build()).toUri(Intent.URI_INTENT_SCHEME)
}

/** Room at the edges: a TV may cut off the outermost part of the picture. */
fun Modifier.tvEdges(): Modifier = if (Tv.on) padding(horizontal = 32.dp, vertical = 18.dp) else this

/** Coming back to the menu with the arrows lands where you were in it, or on the page you are on. */
fun Modifier.keepPlace(here: FocusRequester): Modifier = focusRestorer(here).focusGroup()

/** Where the remote was on a page, so coming back to it lands there again. */
class Spot(var last: String = "") {
    val requester = FocusRequester()
    /** The thing to start on is on screen. */
    var here by mutableStateOf(false)
}
val LocalSpot = compositionLocalOf { Spot() }
/** The row a poster is in: the same film can be in two of them. */
val LocalRow = compositionLocalOf { "" }
/** On a TV: opens the choices of the row a poster is in, from its menu. A button beside every row would stand in the way of the arrows. */
val LocalRowChange = compositionLocalOf<(() -> Unit)?> { null }

@Composable
fun rememberSpot(): Spot = rememberSaveable(saver = Saver({ it.last }, { Spot(it) })) { Spot() }

/** Starts here when coming back from the thing named [id], or on a new page when [first]. */
@Composable
fun Modifier.tvSpot(id: String, first: Boolean = false): Modifier {
    if (!Tv.on) return this
    val spot = LocalSpot.current
    val mine = remember { if (first) spot.last.isEmpty() else spot.last == id }
    if (!mine) return this
    DisposableEffect(spot) { spot.here = true; onDispose { spot.here = false } }
    return focusRequester(spot.requester)
}

/** On a TV, the remote starts (and is after a video) on a page's main button, on what was opened last, or on the first thing there is. */
@Composable
fun Modifier.tvStart(page: Any?, spot: Spot, covered: Boolean): Modifier {
    if (!Tv.on) return this
    val first = remember { FocusRequester() }
    var inside by remember { mutableStateOf(false) }
    LaunchedEffect(page, covered) {
        if (covered) return@LaunchedEffect // a video is in front; once it closes, the remote comes back here
        val began = android.os.SystemClock.uptimeMillis(); var there = 0
        // The page may still be loading, so keep looking for a few seconds, but never pull the remote away once it is being used.
        repeat(60) { n ->
            if (Keys.movedAt > began) return@LaunchedEffect
            if (spot.here) { delay(30); if (runCatching { spot.requester.requestFocus() }.isSuccess) return@LaunchedEffect }
            else if (!inside) { if (spot.last.isEmpty() || n > 15) runCatching { first.requestFocus() } }
            else if (++there > 6 && spot.last.isEmpty()) return@LaunchedEffect
            delay(120)
        }
    }
    return onFocusChanged { inside = it.hasFocus }.focusRequester(first).focusGroup()
}

/** One thing for the TV's home screen. */
data class TvItem(val key: String, val type: String, val title: String, val text: String, val picture: String, val wide: Boolean, val at: Long, val length: Long, val season: Int, val episode: Int, val episodeTitle: String, val kind: Int, val play: Boolean) {
    /** Changes whenever what the home screen shows for it would. */
    val mark get() = "$key|$title|$text|$picture|${at / 60000}|$kind"
}

object TvRows {
    const val CONTINUE = 0; const val NEXT = 1; const val ROW = -1

    /** What goes where, from the Home page's rows. Continue watching and Up next
     *  go to the TV's own "watch next" row; the first other rows fill Frontarr's row. */
    fun plan(home: JSONObject, most: Int = 20): Pair<List<TvItem>, List<TvItem>> {
        fun item(c: Card, kind: Int): TvItem {
            val ep = c.type == "episode"
            return TvItem(c.key, c.type, if (ep) c.show.ifEmpty { c.title } else c.title, if (ep) "${c.number} · ${c.title}" else if (c.note.isNotEmpty()) c.note else if (c.year > 0) "${c.year}" else c.show,
                if (ep) c.showThumb.ifEmpty { c.thumb } else c.thumb, false, c.offset, c.duration, c.season, c.episode, if (ep) c.title else "", kind, c.type == "movie" || c.type == "episode")
        }
        val next = ArrayList<TvItem>(); val row = ArrayList<TvItem>(); val seen = HashSet<String>()
        for (r in home.list("rows")) {
            val t = r.s("title"); val cards = r.cards("cards").filter { it.type in listOf("movie", "episode", "show", "season") }
            when (t) {
                "Continue watching" -> cards.filter { it.type == "movie" || it.type == "episode" }.forEach { if (seen.add(it.key)) next += item(it, CONTINUE) }
                "Up next" -> cards.filter { it.type == "movie" || it.type == "episode" }.forEach { if (seen.add(it.key)) next += item(it, NEXT) }
                "Continue listening" -> {}
                else -> cards.forEach { if (row.size < most && seen.add(it.key)) row += item(it, ROW) }
            }
        }
        return next.take(most) to row
    }

    private fun values(c: Context, i: TvItem, n: Int) = ContentValues().apply {
        put(TvContract.PreviewPrograms.COLUMN_TYPE, when (i.type) { "movie" -> TvContract.PreviewPrograms.TYPE_MOVIE; "episode" -> TvContract.PreviewPrograms.TYPE_TV_EPISODE; "season" -> TvContract.PreviewPrograms.TYPE_TV_SEASON; else -> TvContract.PreviewPrograms.TYPE_TV_SERIES })
        put(TvContract.PreviewPrograms.COLUMN_TITLE, i.title)
        put(TvContract.PreviewPrograms.COLUMN_SHORT_DESCRIPTION, i.text)
        if (i.picture.isNotEmpty()) put(TvContract.PreviewPrograms.COLUMN_POSTER_ART_URI, Art.uri(c, i.picture).toString())
        put(TvContract.PreviewPrograms.COLUMN_POSTER_ART_ASPECT_RATIO, TvContract.PreviewPrograms.ASPECT_RATIO_2_3)
        put(TvContract.PreviewPrograms.COLUMN_INTENT_URI, Tv.link(c, if (i.play) "play" else "title", i.key, i.at, i.title))
        put(TvContract.PreviewPrograms.COLUMN_INTERNAL_PROVIDER_ID, i.key)
        if (i.type == "episode") { put(TvContract.PreviewPrograms.COLUMN_EPISODE_TITLE, i.episodeTitle); put(TvContract.PreviewPrograms.COLUMN_SEASON_DISPLAY_NUMBER, "${i.season}"); put(TvContract.PreviewPrograms.COLUMN_EPISODE_DISPLAY_NUMBER, "${i.episode}") }
        if (i.length > 0) put(TvContract.PreviewPrograms.COLUMN_DURATION_MILLIS, i.length.toInt())
        if (i.at > 0) put(TvContract.PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS, i.at.toInt())
        if (i.kind == ROW) put(TvContract.PreviewPrograms.COLUMN_WEIGHT, 1000 - n)
        else { put(TvContract.WatchNextPrograms.COLUMN_WATCH_NEXT_TYPE, if (i.kind == CONTINUE) TvContract.WatchNextPrograms.WATCH_NEXT_TYPE_CONTINUE else TvContract.WatchNextPrograms.WATCH_NEXT_TYPE_NEXT)
            // Newest first, in the order of the Home page.
            put(TvContract.WatchNextPrograms.COLUMN_LAST_ENGAGEMENT_TIME_UTC_MILLIS, System.currentTimeMillis() - n * 1000L) }
    }

    /** Frontarr's own row, made once. Android shows the first row of an app without asking. */
    private fun channel(c: Context): Long {
        val r = c.contentResolver
        val kept = Api.prefs.getLong("tvChannel", 0)
        if (kept > 0 && r.query(TvContract.buildChannelUri(kept), arrayOf("_id"), null, null, null)?.use { it.count > 0 } == true) return kept
        val v = ContentValues().apply {
            put(TvContract.Channels.COLUMN_TYPE, TvContract.Channels.TYPE_PREVIEW)
            put(TvContract.Channels.COLUMN_DISPLAY_NAME, "Frontarr")
            put(TvContract.Channels.COLUMN_APP_LINK_INTENT_URI, Intent(c, MainActivity::class.java).toUri(Intent.URI_INTENT_SCHEME))
            put(TvContract.Channels.COLUMN_INTERNAL_PROVIDER_ID, "frontarr")
        }
        val id = ContentUris.parseId(r.insert(TvContract.Channels.CONTENT_URI, v) ?: return 0)
        runCatching {
            val d = c.packageManager.getApplicationIcon(c.packageName); val b = Bitmap.createBitmap(160, 160, Bitmap.Config.ARGB_8888)
            d.setBounds(0, 0, 160, 160); d.draw(Canvas(b))
            r.openOutputStream(TvContract.buildChannelLogoUri(id))?.use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }
        }
        TvContract.requestChannelBrowsable(c, id)
        Api.prefs.edit().putLong("tvChannel", id).apply()
        return id
    }

    /** Makes the TV's home screen match the Home page. Does nothing on a phone, or when nothing changed. */
    fun sync(c: Context, home: JSONObject? = null) {
        if (!c.packageManager.hasSystemFeature("android.software.leanback") || c.packageManager.hasSystemFeature("amazon.hardware.fire_tv")) return
        if (Api.cookie.isEmpty()) return
        val r = c.contentResolver
        // Locked or signed out: the home screen shows nothing of what was watched.
        val h = if (Lock.shut) JSONObject() else home ?: runCatching { Api.ask("GET", "home", quiet = true) as JSONObject }.getOrElse { if ((it as? Failure)?.locked == true || (it as? Failure)?.signedOut == true) JSONObject() else return }
        val (next, row) = plan(h)
        val mark = (next + row).joinToString("\n") { it.mark }
        if (mark == Api.prefs.getString("tvMark", null)) return
        runCatching {
            // What someone took off the watch-next row by hand stays off until they watch more of it.
            val gone = HashSet(Api.prefs.getStringSet("tvGone", setOf()) ?: setOf())
            r.query(TvContract.WatchNextPrograms.CONTENT_URI, arrayOf(TvContract.WatchNextPrograms.COLUMN_INTERNAL_PROVIDER_ID, TvContract.WatchNextPrograms.COLUMN_BROWSABLE, TvContract.WatchNextPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS), null, null, null)?.use { q ->
                while (q.moveToNext()) if (q.getInt(1) == 0) gone += q.getString(0) + "@" + q.getLong(2) / 60000
            }
            val want = next.filter { it.key + "@" + it.at / 60000 !in gone }
            Api.prefs.edit().putStringSet("tvGone", gone.filter { g -> next.any { g.startsWith(it.key + "@") } }.toSet()).apply()
            r.delete(TvContract.WatchNextPrograms.CONTENT_URI, null, null)
            want.forEachIndexed { n, i -> r.insert(TvContract.WatchNextPrograms.CONTENT_URI, values(c, i, n)) }
            val ch = channel(c)
            if (ch > 0) {
                r.delete(TvContract.buildPreviewProgramsUriForChannel(ch), null, null)
                row.forEachIndexed { n, i -> r.insert(TvContract.PreviewPrograms.CONTENT_URI, values(c, i, n).apply { put(TvContract.PreviewPrograms.COLUMN_CHANNEL_ID, ch) }) }
            }
            Api.prefs.edit().putString("tvMark", mark).apply()
        }
    }
}

/** Hands the TV's home screen the posters, which need the sign-in to fetch.
 *  Only pictures, only by their own address, and only to read. */
class Art : ContentProvider() {
    companion object {
        fun uri(c: Context, picture: String): Uri = Uri.Builder().scheme("content").authority(c.packageName + ".art").appendPath(picture.hashCode().toUInt().toString(16)).appendQueryParameter("p", picture).build()
        /** Plex's own picture addresses, nothing else. */
        fun allowed(p: String) = p.replace(Regex("^s\\d+_"), "").startsWith("/library/") && ".." !in p && "://" !in p && p.length < 300
    }
    override fun onCreate() = true
    override fun getType(u: Uri) = "image/jpeg"
    override fun openFile(u: Uri, mode: String): ParcelFileDescriptor? {
        val c = context ?: return null
        val p = u.getQueryParameter("p") ?: return null
        if (mode != "r" || !allowed(p)) throw java.io.FileNotFoundException()
        if (Api.cookie.isEmpty()) Api.open(c)
        if (Api.cookie.isEmpty() || Lock.shut) throw java.io.FileNotFoundException()
        val dir = File(c.cacheDir, "tv-art").apply { mkdirs() }
        val f = File(dir, p.hashCode().toUInt().toString(16) + ".jpg")
        if (!f.exists() || f.length() == 0L) {
            val url = Api.image(p) ?: throw java.io.FileNotFoundException()
            Api.http.newCall(Request.Builder().url(url).build()).execute().use { a ->
                if (!a.isSuccessful) throw java.io.FileNotFoundException()
                val t = File(dir, f.name + ".part"); t.outputStream().use { o -> a.body!!.byteStream().copyTo(o) }; t.renameTo(f)
            }
            // Keep the folder small.
            dir.listFiles()?.sortedByDescending { it.lastModified() }?.drop(120)?.forEach { it.delete() }
        }
        return ParcelFileDescriptor.open(f, ParcelFileDescriptor.MODE_READ_ONLY)
    }
    override fun query(u: Uri, a: Array<String>?, s: String?, b: Array<String>?, o: String?): Cursor? = null
    override fun insert(u: Uri, v: ContentValues?): Uri? = null
    override fun delete(u: Uri, s: String?, a: Array<String>?) = 0
    override fun update(u: Uri, v: ContentValues?, s: String?, a: Array<String>?) = 0
}
