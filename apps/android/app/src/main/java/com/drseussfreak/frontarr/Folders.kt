package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import coil.compose.AsyncImage
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.text.DateFormatSymbols

/** A library as its folders on disk. Each folder is a page, so Back goes up one. */
@Composable
fun FoldersPage(p: FolderPage) = Loading(p to Live.lists, { Api.get("folders", "section" to p.library, "key" to p.key) }) { d ->
    val nav = LocalNav.current; val folders = d.list("folders"); val items = d.list("items")
    val shots = items.filter { it.isShot() }.map { it.copy().put("video", it.s("type") == "clip") }; val titles = items.filter { !it.isShot() }
    var open by remember { mutableIntStateOf(-1) }
    LazyVerticalGrid(GridCells.Adaptive(110.dp), Modifier.fillMaxSize(), contentPadding = PaddingValues(12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        item(span = { GridItemSpan(maxLineSpan) }) { Dim(if (folders.isEmpty() && items.isEmpty()) "This folder is empty." else count(folders.size, "folder") + ", " + count(items.size, "title")) }
        items(folders, key = { "f" + it.s("key") }, span = { GridItemSpan(maxLineSpan) }) { f ->
            Row(Modifier.fillMaxWidth().widthIn(max = 560.dp).focusRing().clip(MaterialTheme.shapes.medium).background(MaterialTheme.colorScheme.surfaceVariant).clickable(onClickLabel = "Open") { nav.open(FolderPage(p.library, f.s("key"), f.s("title"))) }.padding(14.dp)) { Text("📁  " + f.s("title"), Modifier.semantics { contentDescription = "Folder " + f.s("title") }, maxLines = 2, overflow = TextOverflow.Ellipsis) }
        }
        items(shots, key = { "p" + it.s("key") }) { s -> Shot(s) { open = shots.indexOf(s) } }
        items(titles, key = { "t" + it.s("key") }) { t ->
            if (t.optBoolean("plain")) Column { Picture(t.s("thumb"), name = t.s("title")); Text(t.s("title"), maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = FontWeight.SemiBold); Dim("Not copied yet") } else Poster(t.card())
        }
    }
    if (open >= 0) PhotoPager(shots, open) { open = -1 }
}
private fun JSONObject.isShot() = s("type") == "photo" || s("type") == "clip"

/** One photo, video or album as a square. A video plays when tapped. */
@Composable
fun Shot(p: JSONObject, show: () -> Unit) {
    val nav = LocalNav.current; val album = p.optBoolean("album"); val video = p.optBoolean("video")
    Column(Modifier.focusRing().clickable(onClickLabel = if (video) "Play" else "Open") { if (album) nav.open(Album(p.s("key"), p.s("title"))) else if (video) nav.start(Play(p.s("key"), 0)) else show() }.semantics(true) { contentDescription = (if (video) "Video " else "") + p.s("title") }) {
        Box { Picture(p.s("thumb"), "photo", "", 1f); if (video) Text("▶", Modifier.align(Alignment.Center).clip(MaterialTheme.shapes.extraLarge).background(Color(0x99000000)).padding(horizontal = 14.dp, vertical = 8.dp), color = Color.White) }
        if (album) Text(p.s("title"), maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** The photos one at a time, by swiping or with the buttons. */
@Composable
fun PhotoPager(shots: List<JSONObject>, at: Int, close: () -> Unit) {
    val nav = LocalNav.current
    Dialog(close, DialogProperties(usePlatformDefaultWidth = false)) {
        val s = rememberPagerState(at.coerceIn(0, maxOf(0, shots.lastIndex))) { shots.size }; val scope = rememberCoroutineScope()
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            HorizontalPager(s) { AsyncImage(Api.image(shots[it].s("thumb"), "photo"), shots[it].s("title"), Modifier.fillMaxSize(), contentScale = ContentScale.Fit) }
            Row(Modifier.align(Alignment.BottomCenter).padding(20.dp), Arrangement.spacedBy(8.dp)) {
                FilledTonalButton({ scope.launch { if (s.currentPage > 0) s.animateScrollToPage(s.currentPage - 1) } }, Modifier.focusRing()) { Text("Previous") }
                shots.getOrNull(s.currentPage)?.takeIf { it.optBoolean("video") }?.let { v -> Button({ close(); nav.start(Play(v.s("key"), 0)) }, Modifier.focusRing()) { Text("Play video") } }
                FilledTonalButton(close, Modifier.focusRing()) { Text("Close") }
                FilledTonalButton({ scope.launch { if (s.currentPage < shots.lastIndex) s.animateScrollToPage(s.currentPage + 1) } }, Modifier.focusRing()) { Text("Next") }
            }
        }
    }
}

@Composable
fun PhotoGrid(l: List<JSONObject>, top: @Composable () -> Unit = {}) {
    val shots = remember(l) { l.filter { !it.optBoolean("album") } }; var open by remember(l) { mutableIntStateOf(-1) }
    LazyVerticalGrid(GridCells.Adaptive(110.dp), Modifier.fillMaxSize(), contentPadding = PaddingValues(12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        item(span = { GridItemSpan(maxLineSpan) }) { top() }
        items(l, key = { it.s("key") }) { p -> Shot(p) { open = shots.indexOf(p) } }
    }
    if (open >= 0) PhotoPager(shots, open) { open = -1 }
}

/** A photo library: its albums, everything at once by when it was taken, or its folders. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PhotoLibrary(lib: JSONObject) {
    val id = lib.s("id"); val nav = LocalNav.current
    // The same choice as on the web, kept per library.
    var s by remember { mutableStateOf(Api.settings.optJSONObject("library")?.optJSONObject(id)?.copy() ?: JSONObject()) }
    var every by remember { mutableStateOf<List<JSONObject>?>(null) }
    fun set(k: String, v: String) { s = s.copy().put(k, v); Api.keep("library", (Api.settings.optJSONObject("library") ?: JSONObject()).copy().put(id, s)) }
    val all = s.s("view") == "all"
    // The years come from everything in the library, so a filter never hides them.
    val years = every.orEmpty().map { it.s("taken").take(4) }.filter { it.length == 4 && it.all(Char::isDigit) }.distinct().sortedDescending()
    Column(Modifier.fillMaxSize()) {
        FlowRow(Modifier.padding(horizontal = 12.dp), Arrangement.spacedBy(6.dp)) {
            Choice("Show", listOf("albums" to "Albums", "all" to "All photos", "folders" to "Folders"), if (all) "all" else "albums", show = true) { if (it == "folders") nav.open(FolderPage(id, "", lib.s("title"))) else set("view", it) }
            if (all) {
                Choice("Year", listOf("" to "Any year") + (if (s.s("year").isNotEmpty() && s.s("year") !in years) listOf(s.s("year") to s.s("year")) else listOf()) + years.map { it to it }, s.s("year"), show = true) { set("year", it) }
                Choice("Month", listOf("" to "Any month") + DateFormatSymbols.getInstance().months.take(12).mapIndexed { i, m -> "${i + 1}" to m }, s.s("month"), show = true) { set("month", it) }
                Choice("Kind", listOf("" to "Photos and videos", "photo" to "Photos", "video" to "Videos"), s.s("kind"), show = true) { set("kind", it) }
            }
        }
        val pick = listOf("year", "month", "kind").map { it to s.s(it) }.filter { it.second.isNotEmpty() }
        key(all, pick) {
            Loading("$all$pick", {
                if (!all) Api.getAll("photos", "section" to id).objects()
                else { val e = every ?: Api.getAll("photos", "section" to id, "flat" to "1").objects().also { every = it }; if (pick.isEmpty()) e else Api.getAll("photos", "section" to id, "flat" to "1", *pick.toTypedArray()).objects() }
            }) { l -> PhotoGrid(l) { if (all) Dim(if (l.isEmpty()) "Nothing matches. Try another year or month." else "%,d photos and videos".format(l.size)) else if (l.isEmpty()) Dim("Nothing here yet.") } }
        }
    }
}
