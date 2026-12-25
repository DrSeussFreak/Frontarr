package com.drseussfreak.frontarr

import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.setValue
import coil.Coil
import coil.request.CachePolicy
import coil.request.ImageRequest
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

// The device's own copy, for reading. While the server answers, the app keeps
// what this person sees there (libraries, titles with their progress, lists
// and Home) in a small database on the phone, and asks the server only for
// what changed since last time (GET /api/changes, see sync.go on the server).
// When no server answers, the pages are drawn from this copy: it gives the
// same answers the server would, as far as it can. Nothing is ever sent to
// the server from here, and no Plex sign-in is kept: only what is shown.
//
// Posters are the pictures the app already keeps (up to 1 GB, the least
// recently used go first, see MainActivity); the ones for Home and the first
// screen of each library are fetched ahead, off metered networks.

/** Whether a card counts as watched, and how many episodes under it are left: as the server works it out. */
fun keptSeen(type: String, views: Int, leaves: Int, seen: Int): Pair<Boolean, Int> =
    if (type == "show" || type == "season") maxOf(leaves - seen, 0).let { (leaves > 0 && it == 0) to it } else (views > 0) to 0

/** The column a library is ordered by here; anything the copy can't order by goes by title. */
fun keptOrder(sort: String, desc: Boolean): String {
    val by = when (sort) { "added" -> "addedAt"; "year" -> "year"; "released" -> "released"; "rating" -> "rating"; "runtime" -> "duration"; "lastWatched" -> "lastAt"; "plays" -> "views"; "myRating" -> "myRating"; "random" -> "random()"; else -> "" }
    return (if (by.isEmpty()) "" else by + (if (desc && by != "random()") " DESC" else "") + ",") + "sort" + (if (desc && (sort.isEmpty() || sort == "title")) " DESC" else "") + ",showTitle COLLATE NOCASE,season,episode,key"
}

/** For LIKE: the person's words, with nothing in them meaning anything special. */
fun keptLike(q: String) = q.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_")

/** The saved answer to "who am I", as it is used with no server: only what can be read here is offered. */
fun keptMe(me: JSONObject): JSONObject = me.copy().apply {
    put("kept", true); put("live", false); put("backtrackarr", false); put("owner", false); put("locked", false); put("bedtime", JSONObject.NULL)
    put("sections", JSONArray(list("sections").filter { it.s("kind") != "photo" && it.s("type") != "photo" }))
}

/** Which changes may wait for the server when none answers: the same few it takes later (later.go on the server). */
fun laterWaits(method: String, path: String, body: JSONObject?): Boolean {
    if (method != "POST") return false
    val b = body ?: JSONObject()
    return when {
        path == "progress" -> b.s("live").isEmpty() && b.s("key").isNotEmpty() && b.s("state") in setOf("stopped", "paused")
        path.startsWith("watched/") || path.startsWith("rate/") -> path.substringAfter("/").let { it.isNotEmpty() && it.all(Char::isDigit) }
        path == "prefs" -> true
        Regex("list/\\d+/edit").matches(path) -> b.s("op") == "add" && b.strings("keys").isNotEmpty() || b.s("op") == "remove" && b.optJSONObject("item")?.s("key")?.isNotEmpty() == true
        else -> false
    }
}

/** Settings saved all at once, as the single ones that differ: each goes to the server by itself, so another device's other setting stays. */
fun laterPrefs(was: JSONObject, now: JSONObject): List<Pair<String, Any?>> =
    (now.keys().asSequence().filter { !was.has(it) || was.get(it).toString() != now.get(it).toString() }.map { it to now.get(it) } +
        was.keys().asSequence().filter { !now.has(it) }.map { it to null }).toList().sortedBy { it.first }

/** A list's titles after one edit made here: added at the end, or one taken out (the nth of that title, counted from 0). */
fun laterList(keys: List<String>, edit: JSONObject): List<String> = when (edit.s("op")) {
    "add" -> keys + edit.strings("keys").filter { !edit.optBoolean("once") || it !in keys }
    "remove" -> { val k = edit.optJSONObject("item")?.s("key") ?: ""; val nth = edit.optJSONObject("item")?.optInt("nth") ?: 0; var seen = 0; keys.filter { it != k || seen++ != nth } }
    else -> keys
}

/** Whether it is time to catch up by itself: at once when changes made here are waiting, otherwise only every so often, so the battery isn't spent on it. */
fun keptDue(now: Long, last: Long, waiting: Int, every: Long): Boolean = waiting > 0 || last <= 0 || now - last >= every || now < last

/** Whose copy this is: another person, or another server, starts it over. */
fun keptWho(me: JSONObject) = me.s("name") + "\n" + me.s("server")

object Kept {
    private var db: SQLiteDatabase? = null
    /** Titles in the copy. */
    var count by mutableIntStateOf(0); private set
    /** When it last caught up with the server. */
    var asOf by mutableLongStateOf(0L); private set
    private val busy = Mutex()
    private var soon: Job? = null
    private var again = false
    private var app: Context? = null

    private val schema = listOf(
        "CREATE TABLE IF NOT EXISTS titles(key TEXT PRIMARY KEY, section TEXT, type TEXT, title TEXT, sort TEXT COLLATE NOCASE, year INT, thumb TEXT, art TEXT, showTitle TEXT, showKey TEXT, parent TEXT, season INT, episode INT, duration INT, addedAt INT, summary TEXT, studio TEXT, contentRating TEXT, released TEXT, rating REAL, leaves INT, place INT, views INT, seen INT, lastAt INT, myRating REAL)",
        "CREATE INDEX IF NOT EXISTS titles_browse ON titles(section,type,sort)",
        "CREATE INDEX IF NOT EXISTS titles_show ON titles(showKey,type)",
        "CREATE INDEX IF NOT EXISTS titles_parent ON titles(parent)",
        "CREATE TABLE IF NOT EXISTS lists(id INTEGER PRIMARY KEY, json TEXT)",
        "CREATE TABLE IF NOT EXISTS kv(k TEXT PRIMARY KEY, v TEXT)",
        // Changes made with no server, until the server has them: each with an id of its own and the time it was made.
        "CREATE TABLE IF NOT EXISTS later(n INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT, at INT, path TEXT, body TEXT, target TEXT, tries INT DEFAULT 0)",
    )

    fun open(c: Context) {
        if (db != null) return
        app = c.applicationContext
        db = runCatching { object : SQLiteOpenHelper(c.applicationContext, "kept.db", null, 1) {
            override fun onCreate(d: SQLiteDatabase) { schema.forEach(d::execSQL) }
            override fun onUpgrade(d: SQLiteDatabase, o: Int, n: Int) { listOf("titles", "lists", "kv").forEach { d.execSQL("DROP TABLE IF EXISTS $it") }; onCreate(d) }
        }.writableDatabase.also { d -> schema.forEach(d::execSQL) } }.getOrNull() // a copy from before changes were kept gets their table
        look()
    }
    /** Changes made here that the server doesn't have yet. */
    var waiting by mutableIntStateOf(0); private set
    private fun look() { waiting = number("SELECT count(*) FROM later").toInt(); count = number("SELECT count(*) FROM titles").toInt(); asOf = kv("at").toLongOrNull() ?: 0; has = kv("marker").isNotEmpty() && json("me") != null }
    private fun number(q: String, vararg a: String): Long = db?.rawQuery(q, a)?.use { if (it.moveToFirst()) it.getLong(0) else 0 } ?: 0
    private fun kv(k: String): String = db?.rawQuery("SELECT v FROM kv WHERE k=?", arrayOf(k))?.use { if (it.moveToFirst()) it.getString(0) else "" } ?: ""
    private fun setKV(k: String, v: String) { db?.execSQL("INSERT OR REPLACE INTO kv(k,v) VALUES(?,?)", arrayOf(k, v)) }
    private fun json(k: String): JSONObject? = kv(k).takeIf { it.isNotEmpty() }?.let { runCatching { JSONObject(it) }.getOrNull() }

    /** There is something to show without a server: a copy that was filled, of someone still signed in here. */
    val ready: Boolean get() = has && Api.cookie.isNotEmpty()
    private var has by androidx.compose.runtime.mutableStateOf(false)
    /** "Who am I", as last answered by the server and cut down to what can be read here. */
    fun me(): JSONObject? = json("me")?.let(::keptMe)
    /** Whose copy this is ([keptWho]); empty when there is none. */
    val who: String get() = runCatching { kv("who") }.getOrDefault("")
    fun menu(): JSONObject = json("smart") ?: JSONObject()

    /** Forgets everything: signed out, or someone else signed in. */
    fun wipe() { soon?.cancel(); db?.let { d -> listOf("titles", "lists", "kv", "later").forEach { d.execSQL("DELETE FROM $it") } }; look() }

    /** The server answered who is signed in: remembered for when it doesn't, and the copy catches up. */
    fun signedIn(me: JSONObject, menu: JSONObject) {
        if (db == null) return
        if (kv("who") != keptWho(me)) { wipe(); setKV("who", keptWho(me)) }
        setKV("me", me.toString()); setKV("smart", menu.toString())
        later()
    }

    /** Catches up in a moment; asked for many times at once, it happens once. */
    fun later() {
        if (soon?.isActive == true) { again = true; return }
        soon = Api.scope.launch { do { again = false; delay(1500); catchUp() } while (again) }
    }

    /** While the app is open or playing: catches up when ten minutes have gone by without (the live line usually does it sooner). */
    fun sometimes() { if (has && !Api.onCopy && keptDue(System.currentTimeMillis(), asOf, waiting, 10 * 60_000L)) later() }

    /**
     * With the app closed (from the 15-minute check-in, Checkin.kt): sends what was changed here and catches up,
     * at most once an hour unless changes are waiting, so opening the app later shows what is true now even with no server.
     * It asks as "nobody is here", so it doesn't put off the lock, and does nothing when locked or signed out.
     */
    suspend fun background() {
        if (db == null || !has || Api.onCopy || Api.server.isEmpty() || Api.cookie.isEmpty()) return
        if (!keptDue(System.currentTimeMillis(), maxOf(asOf, kv("tried").toLongOrNull() ?: 0), waiting, 60 * 60_000L)) return
        setKV("tried", System.currentTimeMillis().toString()) // also when it fails: not again for an hour
        val me = Api.me ?: try { withContext(Dispatchers.IO) { Api.ask("GET", "me", quiet = true, direct = true) as? JSONObject } } catch (e: CancellationException) { throw e } catch (e: Exception) { null } ?: return
        catchUp(me, ahead = false)
    }

    /** Asks the server what changed since the marker and takes it in. Quietly: when it can't, the copy stays as it was. */
    suspend fun catchUp() { catchUp(Api.me ?: return, ahead = true) }
    private suspend fun catchUp(me: JSONObject, ahead: Boolean) {
        if (db == null || Api.onCopy || !me.optBoolean("signedIn") || me.optBoolean("locked") || kv("who") != keptWho(me)) return
        busy.withLock {
            try {
                var sent = false
                val changed = withContext(Dispatchers.IO) {
                    sent = send() // what was changed here goes first, so what comes back already has it
                    var any = sent
                    for (part in 0 until 500) {
                        val a = Api.ask("GET", "changes", mapOf("since" to kv("marker")), quiet = true, direct = true) as? JSONObject ?: break
                        if (kv("who") != keptWho(me)) break // someone else signed in meanwhile
                        any = take(a) || any
                        if (!a.optBoolean("more")) break
                    }
                    any
                }
                look()
                if (sent) { Api.refreshSettings(); Api.changes++ } // the pages and the settings, as the server has them now
                if (changed && ahead) ahead()
            } catch (e: CancellationException) { throw e } catch (e: Exception) { /* next time */ }
        }
    }

    // ---- changes made with no server (step 5): kept here first, sent when the server answers ----

    /**
     * Keeps a change that can't reach the server now, and makes it in the copy so the pages show it.
     * Null when it isn't one that may wait. The server takes each id once and the newest change wins (later.go).
     */
    fun keep(path: String, body: JSONObject?): JSONObject? {
        val d = db ?: return null
        val b = body ?: JSONObject()
        if (!has || !laterWaits("POST", path, b)) return null
        val now = System.currentTimeMillis()
        fun add(p: String, o: JSONObject, target: String, onlyLast: Boolean) {
            if (onlyLast) d.execSQL("DELETE FROM later WHERE target=?", arrayOf(target))
            d.execSQL("INSERT INTO later(id,at,path,body,target) VALUES(?,?,?,?,?)", arrayOf<Any>(java.util.UUID.randomUUID().toString(), now, p, o.toString(), target))
        }
        d.beginTransaction()
        try {
            val key = path.substringAfter("/")
            when {
                path == "prefs" -> {
                    val me = json("me") ?: return null
                    laterPrefs(me.optJSONObject("prefs") ?: JSONObject(), b).forEach { (k, v) -> add("pref", JSONObject().put("key", k).put("value", v ?: JSONObject.NULL), "pref:$k", true) }
                    setKV("me", me.put("prefs", b.copy()).toString())
                }
                path == "progress" -> {
                    val k = b.s("key"); val t = maxOf(b.optLong("time"), 0); val dur = b.optLong("duration")
                    add(path, b, "place:$k", true) // only where it was left last
                    if (dur > 0 && t >= dur * 9 / 10) d.execSQL("UPDATE titles SET views=max(views,1),place=0,lastAt=? WHERE key=?", arrayOf<Any>(now / 1000, k))
                    else d.execSQL("UPDATE titles SET place=?,lastAt=? WHERE key=?", arrayOf<Any>(t, now / 1000, k))
                    counted(d, k)
                }
                path.startsWith("watched/") -> {
                    add(path, b, "seen:$key", false)
                    val v = if (b.optBoolean("watched")) 1 else 0
                    // A series or a season: everything under it, too.
                    d.execSQL("UPDATE titles SET views=?1,place=0 WHERE key=?2 OR ((showKey=?2 OR parent=?2) AND type IN('episode','track'))", arrayOf<Any>(v, key))
                    d.execSQL("UPDATE titles SET seen=(SELECT count(*) FROM titles e WHERE e.type='episode' AND e.views>0 AND (e.parent=titles.key OR e.showKey=titles.key)) WHERE type IN('show','season') AND (key=?1 OR showKey=?1 OR parent=?1)", arrayOf(key))
                    counted(d, key)
                }
                path.startsWith("rate/") -> { add(path, b, "rate:$key", false); d.execSQL("UPDATE titles SET myRating=? WHERE key=?", arrayOf<Any>(maxOf(b.optDouble("rating", 0.0), 0.0), key)) }
                else -> { // a list edit
                    val id = path.split("/")[1]
                    val l = allLists().firstOrNull { it.optLong("id").toString() == id } ?: return null
                    // Only a plain list: one made by rules, or the watchlist, is worked out by the server.
                    if (l.optBoolean("smart") || l.s("kind") !in setOf("fixed", "collection")) return null
                    add(path, b, "list:$id", false)
                    val keys = laterList(l.strings("keys"), b)
                    d.execSQL("INSERT OR REPLACE INTO lists(id,json) VALUES(?,?)", arrayOf<Any>(l.optLong("id"), l.put("keys", JSONArray(keys)).put("count", keys.size).toString()))
                }
            }
            d.setTransactionSuccessful()
        } finally { d.endTransaction() }
        waiting = number("SELECT count(*) FROM later").toInt()
        return obj("ok" to true, "later" to true)
    }
    /** After an episode changed here: how many its season and its series have seen. */
    private fun counted(d: SQLiteDatabase, key: String) {
        d.execSQL("UPDATE titles SET seen=(SELECT count(*) FROM titles e WHERE e.type='episode' AND e.views>0 AND (e.parent=titles.key OR e.showKey=titles.key)) WHERE type IN('show','season') AND key IN(SELECT parent FROM titles WHERE key=?1 AND type='episode' UNION SELECT showKey FROM titles WHERE key=?1 AND type='episode')", arrayOf(key))
    }

    /** Sends what was kept, oldest first. The server says what it did with each; only what it couldn't do just now stays. True when anything was taken. */
    private fun send(): Boolean {
        val d = db ?: return false
        var any = false
        for (round in 0 until 20) {
            val rows = d.rawQuery("SELECT n,id,at,path,body FROM later ORDER BY n LIMIT 200", null).use { c -> buildList { while (c.moveToNext()) add(listOf(c.getString(0), c.getString(1), c.getString(2), c.getString(3), c.getString(4))) } }
            if (rows.isEmpty()) break
            val changes = JSONArray(rows.map { r -> obj("id" to r[1], "at" to r[2].toLong(), "method" to "POST", "path" to r[3], "body" to JSONObject(r[4])) })
            val a = Api.ask("POST", "later", body = obj("now" to System.currentTimeMillis(), "device" to android.os.Build.MODEL, "changes" to changes), quiet = true, direct = true) as? JSONObject ?: break
            val said = a.list("results").associate { it.s("id") to it.s("outcome") }
            var left = 0; var out = 0
            for (r in rows) when (said[r[1]]) {
                "again", null -> { d.execSQL("UPDATE later SET tries=tries+1 WHERE n=?", arrayOf(r[0])); left++ }
                else -> { if (said[r[1]] == "older" || said[r[1]] == "refused") out++; d.execSQL("DELETE FROM later WHERE n=?", arrayOf(r[0])); any = true }
            }
            d.execSQL("DELETE FROM later WHERE tries>=8") // it never worked: given up, so the rest isn't held back for ever
            if (out > 0) Api.notice = if (out == 1) "One change made offline was left out: something newer was there already." else "$out changes made offline were left out: something newer was there already."
            if (left > 0) break
        }
        waiting = number("SELECT count(*) FROM later").toInt()
        return any
    }

    /** Takes one answer in, all of it or none. True when it changed anything. */
    private fun take(a: JSONObject): Boolean {
        val d = db ?: return false
        var any = false
        d.beginTransaction()
        try {
            if (a.optBoolean("reset")) { d.execSQL("DELETE FROM titles"); d.execSQL("DELETE FROM lists"); d.execSQL("DELETE FROM kv WHERE k IN('home','libraries')"); any = true }
            a.optJSONArray("libraries")?.let { setKV("libraries", it.toString()); any = true }
            val put = d.compileStatement("INSERT OR REPLACE INTO titles VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
            for (t in a.list("titles")) {
                listOf("key", "section", "type", "title").forEachIndexed { i, k -> put.bindString(i + 1, t.s(k)) }
                put.bindString(5, t.s("sort").ifEmpty { t.s("title") })
                put.bindLong(6, t.optLong("year"))
                listOf("thumb", "art", "show", "showKey", "parent").forEachIndexed { i, k -> put.bindString(i + 7, t.s(k)) }
                listOf("season", "episode", "duration", "added").forEachIndexed { i, k -> put.bindLong(i + 12, t.optLong(k)) }
                listOf("summary", "studio", "contentRating", "released").forEachIndexed { i, k -> put.bindString(i + 16, t.s(k)) }
                put.bindDouble(20, t.optDouble("rating", 0.0))
                listOf("leaves", "offset", "views", "seen", "last").forEachIndexed { i, k -> put.bindLong(i + 21, t.optLong(k)) }
                put.bindDouble(26, t.optDouble("myRating", 0.0))
                put.executeInsert(); any = true
            }
            for (l in a.list("lists")) { d.execSQL("INSERT OR REPLACE INTO lists(id,json) VALUES(?,?)", arrayOf<Any>(l.optLong("id"), l.toString())); any = true }
            a.optJSONObject("gone")?.let { g ->
                g.strings("titles").forEach { d.execSQL("DELETE FROM titles WHERE key=?", arrayOf(it)); any = true }
                g.strings("lists").forEach { d.execSQL("DELETE FROM lists WHERE id=?", arrayOf(it)); any = true }
            }
            a.optJSONArray("home")?.let { setKV("home", it.toString()); any = true }
            setKV("marker", a.s("marker")); setKV("at", System.currentTimeMillis().toString())
            d.setTransactionSuccessful()
        } finally { d.endTransaction() }
        return any
    }

    /** Posters for Home and the first screen of each library, fetched ahead so they are there without a server. Not on a metered network. */
    private fun ahead() {
        val c = app ?: return
        val net = c.getSystemService(android.net.ConnectivityManager::class.java)
        if (net == null || net.isActiveNetworkMetered) return
        Api.scope.launch(Dispatchers.IO) {
            val thumbs = LinkedHashSet<String>()
            runCatching {
                home().list("rows").forEach { r -> r.cards("cards").forEach { thumbs += it.picture } }
                db?.rawQuery("SELECT DISTINCT section,type FROM titles WHERE type IN('movie','show','artist','album')", null)?.use { s ->
                    while (s.moveToNext()) cards("WHERE t.section=? AND t.type=? ORDER BY t.sort LIMIT 60", s.getString(0), s.getString(1)).forEach { thumbs += it.optString("thumb") }
                }
            }
            val loader = Coil.imageLoader(c)
            thumbs.mapNotNull { Api.image(it) }.take(600).forEach { u ->
                loader.enqueue(ImageRequest.Builder(c).data(u).size(8).memoryCachePolicy(CachePolicy.DISABLED).build())
                delay(40)
            }
        }
    }

    // ---- the server's answers, from the copy ----

    private const val CARD = "SELECT t.key,t.type,t.title,t.year,t.thumb,t.showTitle,t.showKey," +
        "CASE t.type WHEN 'episode' THEN ifnull((SELECT x.thumb FROM titles x WHERE x.key=t.showKey),'') WHEN 'track' THEN ifnull((SELECT x.thumb FROM titles x WHERE x.key=t.parent),'') ELSE '' END," +
        "t.season,t.episode,t.duration,t.place,t.views,t.leaves,t.seen FROM titles t "
    private fun card(c: Cursor): JSONObject {
        val (watched, left) = keptSeen(c.getString(1), c.getInt(12), c.getInt(13), c.getInt(14))
        return obj("key" to c.getString(0), "type" to c.getString(1), "title" to c.getString(2), "year" to c.getInt(3), "thumb" to c.getString(4), "show" to c.getString(5), "showKey" to c.getString(6), "showThumb" to c.getString(7),
            "season" to c.getInt(8), "episode" to c.getInt(9), "duration" to c.getLong(10), "offset" to c.getLong(11), "watched" to watched, "left" to left)
    }
    private fun cards(where: String, vararg a: String): List<JSONObject> = db?.rawQuery(CARD + where, a)?.use { c -> buildList { while (c.moveToNext()) add(card(c)) } } ?: listOf()
    /** Cards for these keys, in their order; keys the copy doesn't have are left out. */
    private fun byKeys(keys: List<String>): List<JSONObject> {
        val got = HashMap<String, JSONObject>()
        keys.distinct().chunked(400).forEach { part -> cards("WHERE t.key IN(" + part.joinToString(",") { "?" } + ")", *part.toTypedArray()).forEach { got[it.optString("key")] = it } }
        return keys.mapNotNull { got[it] }
    }
    private fun arr(l: List<JSONObject>) = JSONArray(l)

    private fun home(): JSONObject {
        val rows = runCatching { JSONArray(kv("home")) }.getOrNull().objects().mapNotNull { r ->
            val cs = byKeys(r.strings("keys"))
            if (cs.isEmpty()) null else obj("title" to r.s("title"), "link" to r.s("link"), "cards" to arr(cs), "total" to cs.size)
        }
        return obj("rows" to arr(rows))
    }

    private fun items(q: Map<String, String>): JSONObject {
        var where = "WHERE t.section=? AND t.type=?"; val a = mutableListOf(q["section"] ?: "", q["type"] ?: "")
        q["letter"]?.takeIf { it.isNotEmpty() }?.let { l -> if (l == "#") where += " AND NOT upper(substr(t.sort,1,1)) BETWEEN 'A' AND 'Z'" else { where += " AND upper(substr(t.sort,1,1))=?"; a += l.uppercase() } }
        val total = number("SELECT count(*) FROM titles t $where", *a.toTypedArray())
        val at = maxOf(0, q["offset"]?.toIntOrNull() ?: 0)
        return obj("total" to total, "marks" to JSONArray(), "cards" to arr(cards("$where ORDER BY " + keptOrder(q["sort"] ?: "", q["desc"] == "1") + " LIMIT 100 OFFSET $at", *a.toTypedArray())))
    }

    private fun search(q: Map<String, String>): JSONObject {
        val e = keptLike((q["q"] ?: "").trim()); val at = maxOf(0, q["offset"]?.toIntOrNull() ?: 0)
        if (e.isEmpty()) return obj("cards" to JSONArray(), "total" to 0)
        val where = "WHERE t.type IN('movie','show','episode','artist','album','track') AND t.title LIKE ? ESCAPE '\\'"
        return obj("total" to number("SELECT count(*) FROM titles t $where", "%$e%"), "cards" to arr(cards("$where ORDER BY t.title LIKE ? ESCAPE '\\' DESC, t.type IN('episode','track'), t.sort, t.key LIMIT 100 OFFSET $at", "%$e%", "$e%")))
    }

    private fun title(key: String): JSONObject? {
        val c = byKeys(listOf(key)).firstOrNull() ?: return null
        val out = obj("card" to c, "inContinue" to false, "genres" to JSONArray(), "directors" to JSONArray(), "writers" to JSONArray(), "cast" to JSONArray(), "files" to JSONArray(), "badges" to JSONArray(), "scores" to JSONArray(), "links" to JSONObject(), "resume" to "")
        db?.rawQuery("SELECT summary,studio,contentRating,released,rating,art,myRating FROM titles WHERE key=?", arrayOf(key))?.use { r ->
            if (r.moveToFirst()) { out.put("summary", r.getString(0)).put("studio", r.getString(1)).put("contentRating", r.getString(2)).put("released", r.getString(3)).put("rating", r.getDouble(4)).put("art", r.getString(5)).put("myRating", r.getDouble(6)) }
        }
        when (c.optString("type")) {
            "show" -> {
                out.put("seasons", arr(cards("WHERE t.showKey=? AND t.type='season' ORDER BY t.season=0,t.season", key)))
                out.put("episodes", arr(cards("WHERE t.showKey=? AND t.type='episode' ORDER BY t.season=0,t.season,t.episode", key)))
            }
            "season" -> out.put("episodes", arr(cards("WHERE t.parent=? AND t.type='episode' ORDER BY t.episode", key)))
            "artist" -> out.put("albums", arr(cards("WHERE t.parent=? AND t.type='album' ORDER BY t.year DESC,t.sort", key)))
            "album" -> out.put("tracks", arr(cards("WHERE t.parent=? AND t.type='track' ORDER BY t.season,t.episode,t.sort", key)))
        }
        return out
    }

    private fun allLists(): List<JSONObject> = db?.rawQuery("SELECT json FROM lists", null)?.use { c -> buildList { while (c.moveToNext()) runCatching { add(JSONObject(c.getString(0))) } } } ?: listOf()
    /** A list as the lists page names it. */
    private fun named(l: JSONObject) = obj("id" to l.optLong("id"), "name" to l.s("name"), "kind" to l.s("kind"), "source" to l.s("source"), "note" to l.s("note"), "edited" to false, "group" to l.s("group")).apply { if (l.optBoolean("smart")) put("rules", JSONObject()) }
    private val groups = listOf("Music", "TV", "Movies", "Audiobooks", "Photos", "Mixed", "Empty")
    private fun lists(): JSONArray = JSONArray(allLists().sortedWith(compareBy({ groups.indexOf(it.s("group")) }, { it.s("source") != "own" }, { it.s("name").lowercase() })).map { l ->
        named(l).put("count", l.optInt("count")).put("cards", arr(byKeys(l.strings("keys").take(4))))
    })
    private fun list(id: String): JSONObject? {
        val l = allLists().firstOrNull { it.optLong("id").toString() == id } ?: return null
        val cs = byKeys(l.strings("keys"))
        return obj("list" to named(l), "total" to cs.size, "cards" to arr(cs), "missing" to JSONArray(), "home" to false)
    }
    private fun listsPlay(kind: String, group: String): JSONArray = arr(byKeys(allLists().filter { it.s("kind") == kind && it.s("group") == group }.flatMap { it.strings("keys") }.distinct().take(5000)))

    /** What the server would answer to this, from the copy; null for anything the copy doesn't hold. */
    fun answer(path: String, q: Map<String, String>): Any? = runCatching {
        when {
            path == "me" -> me()
            path == "smart" -> menu()
            path == "accounts" || path == "home/row" || path.startsWith("more/") -> JSONObject()
            path == "home/genres" -> JSONArray()
            path == "home" -> home()
            path == "items" -> items(q)
            path == "search" -> search(q)
            path == "lists" -> lists()
            path == "lists/play" -> listsPlay(q["kind"] ?: "", q["group"] ?: "")
            path.startsWith("title/") -> title(path.substringAfter("/"))
            path.startsWith("list/") -> list(path.substringAfter("/"))
            else -> null
        }
    }.getOrNull()

    /** "As it was at 5:12 PM", or with the day when that wasn't today. */
    fun whenKept(c: Context): String {
        if (asOf <= 0) return ""
        val today = android.text.format.DateUtils.isToday(asOf)
        return android.text.format.DateUtils.formatDateTime(c, asOf, android.text.format.DateUtils.FORMAT_SHOW_TIME or (if (today) 0 else android.text.format.DateUtils.FORMAT_SHOW_DATE or android.text.format.DateUtils.FORMAT_ABBREV_MONTH))
    }
}
