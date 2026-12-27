package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.json.JSONObject

// Whole lists. No list ends in "Show more": its full length is there at once, so scrolling and the
// letter strip go anywhere. Titles load just ahead of the scrolling, three parts at a time; a part
// scrolled past is given up, one that fails is asked for again, and parts far away are forgotten.
// The server side is whole.go; the Mac's is Whole.swift and the website's web/whole.js.

class Whole<T : Any>(val size: Int = 100) {
    class Part<T>(val total: Int, val items: List<T>)
    /** The first titles, and where the rest comes from (null: these are all). */
    class Start<T>(val total: Int, val items: List<T>, val view: String = "", val more: (suspend (Int) -> Part<T>)?)

    /** -1 until the first answer. */
    var total by mutableIntStateOf(-1); private set
    var problem by mutableStateOf(""); private set
    private val parts = mutableStateMapOf<Int, List<T>>()
    private var more: (suspend (Int) -> Part<T>)? = null
    /** Asks the page again, from the beginning. */
    var start: (suspend () -> Start<T>)? = null
    private val jobs = mutableMapOf<Int, Job>()
    private var running = 0
    private var version = 0 // the list shown now
    private var view = ""   // the server's name for it, when it keeps one
    private var asked = 0   // the last time the page was asked
    private var near = 0 until 0
    private var again: Job? = null

    val count get() = maxOf(0, total)
    operator fun get(i: Int): T? = parts[i / size]?.getOrNull(i % size)
    /** Everything, when it is all here. */
    val all: List<T>? get() = if (more == null) parts.keys.sorted().flatMap { parts[it]!! } else null
    val held get() = parts.size to running

    /** A list that is all here already. */
    fun set(items: List<T>) { asked++; take(Start(items.size, items, more = null), chop(items)) }
    private fun chop(items: List<T>) = items.chunked(size).withIndex().associate { it.index to it.value }
    private fun take(s: Start<T>, got: Map<Int, List<T>>) {
        version++; jobs.values.forEach { it.cancel() }; jobs.clear()
        more = if (s.items.size >= s.total) null else s.more; view = s.view
        parts.keys.toList().forEach { if (it !in got) parts.remove(it) }; parts.putAll(got)
        total = s.total; problem = ""; want(near)
    }

    /** Asks the page. What shows stays until the new list is here, with the part on screen in it, so nothing blinks. */
    suspend fun load() { start?.let { take(it) } }
    suspend fun take(first: suspend () -> Start<T>) {
        val mine = ++asked; val s = first()
        if (mine != asked) return
        val got = chop(s.items).toMutableMap(); val m = s.more
        if (m != null && !near.isEmpty() && near.first < s.total) {
            for (p in near.first / size..minOf(near.last, s.total - 1) / size) if (p !in got) try { got[p] = m(p * size).items } catch (e: CancellationException) { throw e } catch (e: Exception) { }
            if (mine != asked) return
        }
        take(s, got)
    }
    /** The same, tried again until it works. */
    suspend fun keepLoading() {
        var i = 0
        while (true) {
            Api.loading.incrementAndGet()
            try { load(); return } catch (e: CancellationException) { throw e } catch (e: Exception) { if ((e as? Failure)?.locked != true) problem = e.message ?: "That didn’t load." } finally { Api.loading.decrementAndGet() }
            delay(waits[minOf(i++, waits.lastIndex)] * 2)
        }
    }

    /** These are on screen. The rest is worked out from that: what to ask for, give up and forget. */
    fun want(r: IntRange) {
        near = r; if (more == null || total <= 0) return
        val pages = linkedSetOf<Int>()
        fun add(a: Int, b: Int) { val x = maxOf(0, a); val y = minOf(total - 1, b); if (x <= y) pages.addAll(x / size..y / size) }
        if (!r.isEmpty()) { val n = r.last - r.first + 1; add(r.first, r.last); add(r.last + 1, r.last + n); add(r.first - n, r.first) }
        jobs.keys.filter { it !in pages }.forEach { jobs.remove(it)?.cancel() }
        pages.filter { it !in parts && it !in jobs }.forEach { p -> val v = version; jobs[p] = Api.scope.launch { fetch(p, v) } }
        val mid = maxOf(0, r.first) / size
        parts.keys.filter { kotlin.math.abs(it - mid) > KEPT && it !in pages }.forEach { parts.remove(it) }
    }
    private suspend fun fetch(p: Int, v: Int) {
        delay(30) // flown past: not even asked for
        var i = 0
        while (v == version) {
            val m = more ?: return
            if (running >= MOST) { delay(15); continue }
            running++
            try {
                val x = m(p * size)
                if (v != version) return
                parts[p] = x.items; jobs.remove(p); if (x.total != total) total = x.total
                return
            } catch (e: CancellationException) { throw e } catch (e: Exception) {
                if ((e as? Failure)?.code == 410) { if (v == version) { jobs.remove(p); renew() }; return }
            } finally { running-- }
            delay(waits[minOf(i++, waits.lastIndex)])
        }
    }
    /** The server no longer has this list as it was: the page is asked again, once. */
    private fun renew() { if (again?.isActive != true) again = Api.scope.launch { for (w in listOf(0L, 1000, 3000, 8000, 20000, 60000)) { delay(w); try { load(); break } catch (e: CancellationException) { throw e } catch (e: Exception) { } } } }

    /** One title, fetched if it isn't here. */
    suspend fun sure(i: Int): T? = this[i] ?: more?.invoke(i / size * size)?.items?.getOrNull(i % size)

    /** The titles from one place up to another, loaded or not. The server gives them all at once, only their keys and kinds. */
    suspend fun some(from: Int, to: Int, brief: (T) -> Chosen): List<Chosen> {
        all?.let { return it.subList(minOf(from, it.size), minOf(to, it.size)).map(brief) }
        if (view.isNotEmpty() && !Api.onCopy) try { return Api.get("whole/$view/keys", "from" to "$from", "to" to "$to").list("cards").map { Chosen(it.s("key"), it.s("type")) } } catch (e: Failure) { if (e.code == 410) renew(); throw e }
        // An older server, or the phone's own copy: part by part.
        val out = mutableListOf<Chosen>()
        while (from + out.size < to) { val x = more?.invoke(from + out.size)?.items ?: break; if (x.isEmpty()) break; out += x.take(to - from - out.size).map(brief) }
        return out
    }

    companion object {
        const val MOST = 3; const val KEPT = 8
        val waits = listOf(400L, 1200, 3000, 8000, 20000, 40000)
        private val seen = object : LinkedHashMap<String, Whole<*>>(8, .75f, true) { override fun removeEldestEntry(e: MutableMap.MutableEntry<String, Whole<*>>?) = size > 6 }
        /** The same list when its page is opened again or the phone is turned, so the place in it is kept. */
        @Suppress("UNCHECKED_CAST")
        fun <T : Any> of(name: String, size: Int = 100): Whole<T> = seen.getOrPut(Api.server + "|" + (Api.me?.s("name") ?: "") + "|" + name) { Whole<T>(size) } as Whole<T>

        /** What a page answered with whole=1. An older server, or the phone's own copy, leaves "view" out; then later parts are asked of the page itself, with an offset. */
        fun <T : Any> begin(d: JSONObject, size: Int, read: (JSONObject) -> T, path: String, q: Map<String, String>): Start<T> {
            val items = d.list("cards").map(read); val view = d.s("view"); val total = if (d.has("total") && (view.isNotEmpty() || path == "items" || path == "search")) d.optInt("total") else items.size
            return Start(total, items, view) { at ->
                val x = if (view.isNotEmpty()) Api.part("whole/$view", mapOf("offset" to "$at", "limit" to "$size")) else Api.part(path, q + ("offset" to "$at"))
                Part(if (x.has("total")) x.optInt("total") else total, x.list("cards").map(read))
            }
        }
    }
}

/** A page of the server that knows whole=1. [also] is given the whole first answer. */
fun <T : Any> Whole<T>.ask(path: String, q: Map<String, String>, read: (JSONObject) -> T, also: (JSONObject) -> Unit = {}) {
    start = { val d = Api.any(path, q + ("whole" to "1")); also(d); Whole.begin(d, size, read, path, q) }
}

/** Tells the list what is on screen. [before]: how many things are above it in the same grid. */
@Composable
fun Whole<*>.Follow(state: LazyGridState, before: Int = 1) = LaunchedEffect(this, state, before) {
    snapshotFlow { state.layoutInfo.visibleItemsInfo.let { (it.firstOrNull()?.index ?: 0) to (it.lastOrNull()?.index ?: -1) } }.collect { (a, b) -> want(maxOf(0, a - before)..b - before) }
}
@Composable
fun Whole<*>.Follow(state: LazyListState, before: Int = 1) = LaunchedEffect(this, state, before) {
    snapshotFlow { state.layoutInfo.visibleItemsInfo.let { (it.firstOrNull()?.index ?: 0) to (it.lastOrNull()?.index ?: -1) } }.collect { (a, b) -> want(maxOf(0, a - before)..b - before) }
}

/** Posters of a whole list, with something above; [pick] when they can be ticked (Select.kt). */
@Composable
fun WholePosters(whole: Whole<Card>, state: LazyGridState = rememberLazyGridState(), square: Boolean = false, pick: Picking? = null, top: @Composable () -> Unit = {}) = Column(Modifier.fillMaxSize()) {
    whole.Follow(state)
    LazyVerticalGrid(PosterCells(posterSize()), Modifier.weight(1f).fillMaxWidth(), state, contentPadding = PaddingValues(12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        item(span = { GridItemSpan(maxLineSpan) }) { Column { top(); if (whole.problem.isNotEmpty()) Dim(whole.problem) } }
        items(whole.count) { i -> val c = whole[i]; if (c == null) Waiting(if (square) 1f else 2f / 3) else key(c.key) { if (pick?.on == true) PickPoster(c, pick) else Poster(c) } }
    }
    if (pick?.on == true) PickBar(pick, whole)
}

/** A title that isn't here yet, as large as one that is. */
@Composable
fun Waiting(ratio: Float, words: Boolean = true) = Column(Modifier.padding(4.dp)) {
    Box(Modifier.fillMaxWidth().aspectRatio(ratio).clip(MaterialTheme.shapes.medium).background(MaterialTheme.colorScheme.surfaceVariant))
    if (words) Spacer(Modifier.height(44.dp))
}
