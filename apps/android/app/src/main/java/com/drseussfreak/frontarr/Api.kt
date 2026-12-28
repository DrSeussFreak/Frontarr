package com.drseussfreak.frontarr

import android.content.Context
import android.webkit.CookieManager
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener
import java.io.IOException
import java.net.URLEncoder
import java.util.UUID
import java.util.concurrent.TimeUnit

// What the Frontarr server sends. Everything the app shows comes from it.

fun JSONObject.s(k: String): String = if (isNull(k)) "" else optString(k)
fun JSONObject.list(k: String): List<JSONObject> = optJSONArray(k).objects()
fun JSONArray?.objects(): List<JSONObject> = if (this == null) listOf() else (0 until length()).mapNotNull { optJSONObject(it) }
fun JSONArray?.strings(): List<String> = if (this == null) listOf() else (0 until length()).map { optString(it) }
fun JSONObject.strings(k: String): List<String> = optJSONArray(k).strings()
fun obj(vararg p: Pair<String, Any?>) = JSONObject().apply { p.forEach { put(it.first, it.second) } }
fun JSONObject.copy() = JSONObject(toString())

data class Card(val key: String, val type: String, val title: String, val year: Int = 0, val thumb: String = "", val show: String = "", val showKey: String = "", val showThumb: String = "", val season: Int = 0, val episode: Int = 0, val duration: Long = 0, val offset: Long = 0, val watched: Boolean = false, val left: Int = 0, val nth: Int = 0, /** A line under the title in place of the year: a show's newest episode in "New TV". */ val note: String = "") {
    val isSound get() = type == "artist" || type == "album" || type == "track"
    val picture get() = if (type == "episode" || type == "track") showThumb.ifEmpty { thumb } else thumb
    val number get() = "S$season E$episode"
    val heading get() = if (type == "episode") show.ifEmpty { title } else title
    val detail get() = when (type) { "episode" -> "$number · $title"; "album", "track" -> show; else -> note.ifEmpty { if (year > 0) "$year" else "" } }
    val spoken get() = listOf(heading, detail, if (watched) "watched" else if (left > 0) "$left unwatched" else "").filter { it.isNotEmpty() }.joinToString()
}
fun JSONObject.card() = Card(s("key"), s("type"), s("title"), optInt("year"), s("thumb"), s("show"), s("showKey"), s("showThumb"), optInt("season"), optInt("episode"), optLong("duration"), optLong("offset"), optBoolean("watched"), optInt("left"), optInt("nth"), s("note"))
fun JSONObject.cards(k: String) = list(k).map { it.card() }

/** [locked]: the lock is shut. [confirm]: the PIN is wanted once more for this. */
class Failure(text: String, val signedOut: Boolean = false, val offline: Boolean = false, val code: Int = 0, val locked: Boolean = false, val confirm: Boolean = false) : IOException(text)

object Api {
    lateinit var prefs: android.content.SharedPreferences
    var server by mutableStateOf("")
    var cookie = ""
    var me by mutableStateOf<JSONObject?>(null)
    /** Names BackTrackarr sent along with something else, newer than [me]'s. */
    var moreNames by mutableStateOf<List<JSONObject>>(listOf())
    /** The name a person goes by: their "Name to show" from BackTrackarr when there is one, else their own. Only for showing; what is sent stays the real name. */
    fun person(name: String): String = (moreNames + (me?.list("names") ?: listOf())).firstOrNull { it.s("name").equals(name, true) && it.s("display").isNotEmpty() }?.s("display") ?: name
    var problem by mutableStateOf<String?>(null)
    var menu: JSONObject = JSONObject()
    var notice by mutableStateOf<String?>(null)
    var changes by mutableIntStateOf(0) // pages reload when this moves
    private var saving: Job? = null
    /** Pages asking again because the server said something changed (Live) don't count as someone being here. */
    @Volatile var quietUntil = 0L
    /** Someone pulled down to refresh: for a moment the server is asked to answer from nothing it kept ready (X-Frontarr-Fresh). */
    @Volatile var freshUntil = 0L
    /** Pages being asked for right now; the pull-down's sign turns until there are none. */
    val loading = java.util.concurrent.atomic.AtomicInteger(0)
    /** A pull-down is being answered. */
    var pulling by mutableStateOf(false); private set
    /** A few quiet words under the top bar, gone by themselves. */
    var hint by mutableStateOf<String?>(null)
    const val CANT_REFRESH = "Can’t refresh now: Frontarr isn’t answering. It is tried again by itself."
    /**
     * Refresh, asked for by pulling down or from the menu: the server is asked again for who is in, the menu and
     * whatever page is shown, past the phone's own copy and past what the server keeps ready. With no server it says so, quietly.
     */
    fun refresh() {
        if (pulling) return
        pulling = true
        scope.launch {
            try {
                val began = System.currentTimeMillis()
                val now = server
                val yes = withContext(Dispatchers.IO) { there(now) }
                if (now == server) answered(yes)
                if (!yes) { Way.sooner(0); hint = CANT_REFRESH; return@launch }
                freshUntil = System.currentTimeMillis() + 5000
                reload() // also leaves the phone's copy, now that the server answers
                if (onCopy || problem != null) { hint = CANT_REFRESH; return@launch }
                hint = null; changes++
                delay(300) // the pages begin to ask
                while (loading.get() > 0 && System.currentTimeMillis() - began < 10_000) delay(100)
                Kept.later()
            } finally { delay(250); pulling = false }
        }
    }
    val scope: CoroutineScope = MainScope()
    val http: OkHttpClient = OkHttpClient.Builder().connectTimeout(6, TimeUnit.SECONDS).readTimeout(45, TimeUnit.SECONDS).addInterceptor { c ->
        // The sign-in goes only to Frontarr itself.
        val r = c.request()
        val u = r.url.toString()
        // Indexers and subtitle sites can take over a minute to answer.
        val slow = r.url.encodedPath.let { it.endsWith("/api/arr/releases") || it.contains("/api/arr/subs") }
        (if (slow) c.withReadTimeout(100, TimeUnit.SECONDS) else c).proceed(if (cookie.isNotEmpty() && listOf(server, home, away).any { it.isNotEmpty() && u.startsWith("$it/") }) r.newBuilder().header("Cookie", "frontarr=$cookie").build() else r)
    }.build()

    fun open(c: Context) {
        prefs = c.applicationContext.getSharedPreferences("MainActivity", Context.MODE_PRIVATE)
        HomeWifi.attach(c); PlayOn.watch(); Way.watch(); Live.watch()
        server = prefs.getString("server", "") ?: ""
        cookie = prefs.getString("cookie", "") ?: ""
        which = prefs.getString("which", "auto") ?: "auto"
        home = prefs.getString("home", "") ?: ""; away = prefs.getString("away", "") ?: ""
        if (home.isEmpty() && away.isEmpty()) { if (server.startsWith("https://")) away = server else home = server }
        // The first version showed the web page. Its sign-in carries over.
        if (cookie.isEmpty() && server.isNotEmpty() && !prefs.getBoolean("native", false)) runCatching {
            CookieManager.getInstance().getCookie(server)?.split(";")?.map { it.trim() }?.firstOrNull { it.startsWith("frontarr=") }?.let { keepCookie(it.substringAfter("=")) }
        }
        prefs.edit().putBoolean("native", true).apply()
    }
    fun keepCookie(v: String) { cookie = v; prefs.edit().putString("cookie", v).apply() }
    /** Entering other addresses for Frontarr; the ones in use stay until new ones work. */
    var moving by mutableStateOf(false)
    fun connectTo(a: String) { server = a; prefs.edit().putString("server", a).apply() }
    /** Home is used whenever it answers; away is for everywhere else. */
    var home by mutableStateOf(""); private set
    var away by mutableStateOf(""); private set
    /** "auto" uses home when it answers; "home" and "away" stay with that one. */
    var which by mutableStateOf("auto"); private set
    fun pick(w: String) { which = w; prefs.edit().putString("which", w).apply(); scope.launch { if (choose()) { reload(); changes++ } } }
    var who by mutableStateOf(false)
    /** The accounts used on this device, which the server remembers; the device still holds one sign-in only. */
    var device by mutableStateOf(JSONObject())
    /** Another account is signing in, with someone signed in already. */
    var adding by mutableStateOf(false)
    /** "Who's watching?" was answered since the app opened. */
    var opened by mutableStateOf(false)
    /** Takes this account off the device. The others stay, to choose from. */
    fun signOut() = scope.launch { Sound.stop(); runCatching { Downloads.send() }; attempt { post("logout") }; reload(); changes++ }
    var refreshing by mutableStateOf(false)
    var freshening by mutableStateOf(false) // the Refresh Frontarr box is open
    var typed: Pair<String, String>? = null
    private val notFrontarr get() = Failure("That isn’t Frontarr. Something else answers at $server. Enter the address the Mac app shows under Settings, not the one for Plex.")
    /** The start of the message when the address given was Plex's; the address page then looks for Frontarr by itself. */
    const val PLEX = "That’s Plex’s address"
    private val isPlex get() = Failure("$PLEX, not Frontarr’s ($server). Frontarr usually answers on port 8788.")

    fun url(p: String) = server + p
    fun image(path: String, kind: String = "poster"): String? = if (path.isEmpty() || path.startsWith("/:/")) null else "$server/img?k=$kind&p=" + URLEncoder.encode(path, "UTF-8")

    /** For the sound service, which asks from a player thread. */
    fun ask(method: String, path: String, q: Map<String, String> = mapOf(), body: JSONObject? = null, quiet: Boolean = false, direct: Boolean = false): Any {
        // No server: what the phone kept answers at once (Kept.kt), and nothing is sent.
        // A change made then is kept on the phone, shown in the copy, and sent when the server answers.
        if (onCopy && !direct) { (if (method == "GET") Kept.answer(path, q) else if (method == "POST") Kept.keep(path, body) else null)?.let { return it }; throw Failure(OFFLINE, offline = true) }
        val query = if (q.isEmpty()) "" else "?" + q.entries.joinToString("&") { it.key + "=" + URLEncoder.encode(it.value, "UTF-8") }
        val req = try { Request.Builder().url("$server/api/$path$query") } catch (e: IllegalArgumentException) { throw Failure("That address isn’t valid.") }
        req.method(method, if (method == "GET") null else (body ?: JSONObject()).toString().toRequestBody("application/json".toMediaType()))
        if (quiet || method == "GET" && System.currentTimeMillis() < quietUntil) req.header("X-Frontarr-Quiet", "1") // nobody is here: it doesn't put off the lock
        if (method == "GET" && System.currentTimeMillis() < freshUntil) req.header("X-Frontarr-Fresh", "1") // pulled down: nothing kept ready will do
        val resp = try {
            val r = http.newCall(req.build()).execute()
            // The way there failed, not Frontarr: a proxy such as Cloudflare answered. Reading again is harmless.
            if (method == "GET" && between(r.code)) { r.close(); Thread.sleep(700); http.newCall(req.build()).execute() } else r
        } catch (e: IOException) { answered(false); lost(); if (!direct) (fromCopy(method, path, q) ?: keptForLater(method, path, body))?.let { return it }; throw Failure("Couldn’t reach Frontarr. Check that the computer it runs on is awake and on the same network.", offline = true) }
        resp.use { r ->
            if (between(r.code)) { answered(false); lost(); if (!direct) (fromCopy(method, path, q) ?: keptForLater(method, path, body))?.let { return it }; throw Failure("Your server couldn’t be reached just now (${r.code}). Try again in a moment.", offline = true) }
            answered(true)
            val text = try { r.body?.string() ?: "" } catch (e: IOException) { throw Failure("The connection to Frontarr was cut off.", offline = true) }
            // Plex marks every answer; 32400 is its usual port.
            if (path == "me" && (r.header("X-Plex-Protocol") != null || r.request.url.port == 32400)) throw isPlex
            if (r.code != 200 && path == "me" && runCatching { JSONObject(text).getString("error") }.isFailure) throw notFrontarr
            if (r.code == 423) {
                val j = runCatching { JSONObject(text) }.getOrDefault(JSONObject())
                if (!j.optBoolean("confirm")) scope.launch { Lock.refused() }
                throw Failure(j.s("error").ifEmpty { "Frontarr is locked." }, code = 423, locked = !j.optBoolean("confirm"), confirm = j.optBoolean("confirm"))
            }
            if (r.code != 200) throw Failure(runCatching { JSONObject(text).getString("error") }.getOrDefault("Frontarr couldn’t do that just now (error ${r.code}). Try again in a moment."), r.code == 401, code = r.code)
            r.headers("Set-Cookie").firstOrNull { it.startsWith("frontarr=") }?.let { keepCookie(it.substringAfter("=").substringBefore(";")) }
            return runCatching { JSONTokener(text).nextValue() }.getOrNull()?.takeIf { path != "me" || it is JSONObject } ?: throw if (path == "me") notFrontarr else Failure("This app doesn’t understand the server’s answer. Update both to the same version.")
        }
    }
    // ---- no server: the phone's own copy is shown (Kept.kt) ----
    const val OFFLINE = "You’re offline, so this can’t be done now. Frontarr is tried again by itself."
    /** The pages are drawn from what the phone kept, because no server answers. Only reading; the lock goes by what this device remembers, as it does for downloads. */
    var onCopy by mutableStateOf(false); private set
    /** Starts showing the copy. False when there is none to show. */
    fun enterCopy(): Boolean {
        if (onCopy) return true
        if (!Kept.ready) return false
        val m = Kept.me() ?: return false
        menu = Kept.menu(); device = JSONObject(); Center.info = JSONObject(); Shelf.libraries = listOf()
        m.optJSONObject("prefs")?.let { settings = it }
        me = m; problem = null; onCopy = true; answered(false)
        Way.sooner(3000) // one hiccup shouldn't mean a half minute of old pages: the server is tried again in a moment
        return true
    }
    /** The server stopped answering while someone was in: this page's answer comes from the copy, and so do the next ones. */
    private fun fromCopy(method: String, path: String, q: Map<String, String>): Any? {
        if (method != "GET" || me?.optBoolean("signedIn") != true || me?.optBoolean("locked") == true || !Kept.ready) return null
        return Kept.answer(path, q)?.also { scope.launch { enterCopy() } }
    }

    /** A change that didn't reach the server because nothing answered: kept on the phone and sent when something does. */
    private fun keptForLater(method: String, path: String, body: JSONObject?): Any? {
        if (method != "POST" || me?.optBoolean("signedIn") != true || me?.optBoolean("locked") == true || !Kept.ready) return null
        return Kept.keep(path, body)?.also { Kept.later() }
    }

    /** Asks for the PIN once more when the server wants that, and then goes on. */
    private suspend fun call(method: String, path: String, q: Map<String, String> = mapOf(), body: JSONObject? = null, direct: Boolean = false): Any = try { withContext(Dispatchers.IO) { ask(method, path, q, body, direct = direct) } } catch (e: Failure) {
        if (!e.confirm) throw e
        withContext(Dispatchers.Main) { Lock.again() }
        withContext(Dispatchers.IO) { ask(method, path, q, body, direct = direct) }
    }
    suspend fun get(path: String, vararg q: Pair<String, String>): JSONObject = call("GET", path, q.toMap()) as? JSONObject ?: JSONObject()
    /** An answer that older servers gave as a plain list. */
    suspend fun any(path: String, q: Map<String, String>): JSONObject = call("GET", path, q).let { it as? JSONObject ?: obj("cards" to (it as? JSONArray ?: JSONArray())) }
    /** Parts of a long list wait for nothing else, and one scrolled past is really given up. */
    private val parts by lazy { http.newBuilder().dispatcher(okhttp3.Dispatcher()).build() }
    suspend fun part(path: String, q: Map<String, String>): JSONObject {
        if (onCopy) return any(path, q)
        val c = parts.newCall(Request.Builder().url("$server/api/$path?" + q.entries.joinToString("&") { it.key + "=" + URLEncoder.encode(it.value, "UTF-8") }).build())
        val got = kotlinx.coroutines.suspendCancellableCoroutine<Pair<Int, String>?> { k ->
            k.invokeOnCancellation { c.cancel() }
            fun done(v: Pair<Int, String>?) { if (k.isActive) k.resumeWith(Result.success(v)) }
            c.enqueue(object : okhttp3.Callback {
                override fun onFailure(call: okhttp3.Call, e: IOException) = done(null)
                override fun onResponse(call: okhttp3.Call, response: okhttp3.Response) = done(try { response.use { it.code to (it.body?.string() ?: "") } } catch (e: IOException) { null })
            })
        }
        if (got?.first == 410) throw Failure("This list has changed. Loading it again.", code = 410)
        if (got?.first == 200) withContext(Dispatchers.Default) { runCatching { JSONObject(got.second) }.getOrNull() }?.let { return it }
        // A hiccup on the way: the list asks for this part again itself, and the app isn't "without a server" for it.
        if (got != null && between(got.first)) throw Failure("That part didn’t come. Trying again.", code = got.first)
        // Anything else goes the usual way: the other address, the phone's own copy, the lock.
        return any(path, q)
    }
    suspend fun getAll(path: String, vararg q: Pair<String, String>): JSONArray = call("GET", path, q.toMap()) as? JSONArray ?: JSONArray()
    suspend fun post(path: String, vararg b: Pair<String, Any?>): JSONObject = call("POST", path, body = obj(*b)) as? JSONObject ?: JSONObject()
    suspend fun delete(path: String, vararg b: Pair<String, Any?>) { call("DELETE", path, body = obj(*b)) }
    suspend fun post(path: String, b: JSONObject): JSONObject = call("POST", path, body = b) as? JSONObject ?: JSONObject()

    // ---- finding Frontarr again when its computer got another address ----
    private val quick = OkHttpClient.Builder().connectTimeout(2, TimeUnit.SECONDS).readTimeout(3, TimeUnit.SECONDS).followRedirects(false).build()
    private fun plain(u: String): String? = runCatching { quick.newCall(Request.Builder().url(u).build()).execute().use { if (it.code == 200) it.body?.string() else null } }.getOrNull()
    /** Looks at every address on this network, and returns the first that [ok] accepts. */
    private suspend fun look(port: Int, ok: (String) -> Boolean): String? = withContext(Dispatchers.IO) {
        val nets = runCatching { java.net.NetworkInterface.getNetworkInterfaces().toList() }.getOrDefault(listOf()).filter { it.isUp && !it.isLoopback && !it.isPointToPoint }
            .flatMap { it.inetAddresses.toList() }.filter { it is java.net.Inet4Address && it.isSiteLocalAddress }.map { it.hostAddress!!.substringBeforeLast('.') }.distinct()
        val many = Dispatchers.IO.limitedParallelism(64)
        // Twice: just after the app starts, or on a sleepy Wi-Fi, the first round can miss it.
        (nets + nets).firstNotNullOfOrNull { n -> coroutineScope { (1..254).map { i -> async(many) { "http://$n.$i:$port".takeIf(ok) } }.awaitAll().firstOrNull { it != null } } }
    }
    /** True when the server at [base] knows this sign-in. It is not sent to anyone before that. */
    private fun mine(base: String): Boolean {
        if (cookie.isEmpty()) return false
        val hash = java.security.MessageDigest.getInstance("SHA-256").digest(cookie.toByteArray()).hex()
        val n = ByteArray(16).also { java.security.SecureRandom().nextBytes(it) }.hex()
        val proof = javax.crypto.Mac.getInstance("HmacSHA256").apply { init(javax.crypto.spec.SecretKeySpec(hash.toByteArray(), "HmacSHA256")) }.doFinal("frontarr-hello:$n".toByteArray()).hex()
        return plain("$base/api/hello?id=${hash.take(16)}&n=$n") == proof
    }
    private fun there(base: String) = if (cookie.isEmpty()) plain("$base/healthz")?.trim() == "ok" else mine(base)
    /** A network that isn't named as home, where the home address answered anyway. */
    private var provedOn = ""
    /** Whether home is the one to use. The Home Wi-Fi is only a hint: more patience on it, away at once elsewhere, and set aside once an address stopped answering. */
    private suspend fun near(h: String, afterLoss: Boolean): Boolean = withContext(Dispatchers.IO) {
        val (place, on) = HomeWifi.place()
        if (place == HomeWifi.Place.ELSEWHERE && !afterLoss && on != provedOn) return@withContext false
        var yes = there(h)
        if (place == HomeWifi.Place.HOME) repeat(2) { if (!yes) { delay(1000); yes = there(h) } }
        if (yes && place == HomeWifi.Place.ELSEWHERE) provedOn = on
        yes
    }
    /** Home when it answers, otherwise away. True when that changed the address in use. */
    suspend fun choose(afterLoss: Boolean = false): Boolean {
        val h = home; val a = away
        if (server.isEmpty() || h.isEmpty() || a.isEmpty()) return false
        val w = which
        val to = if (w == "home" || w == "auto" && near(h, afterLoss)) h else a
        if (to == server || which != w || home != h || away != a || server.isEmpty()) return false
        connectTo(to); return true
    }
    /** Where downloads come from: the home address whenever it answers, many times quicker than out and back in through the away one. True when that is home. */
    suspend fun nearest(): Pair<String, Boolean> {
        val now = server; val h = home
        if (h.isEmpty() || now == h) return now to h.isNotEmpty()
        HomeWifi.place().let { (place, on) -> if (place == HomeWifi.Place.ELSEWHERE && on != provedOn) return now to false }
        return if (which != "away" && withContext(Dispatchers.IO) { there(h) }) h to true else now to false
    }
    /** The address in use didn't answer when last asked: the sign says so (Way.kt). */
    var noServer by mutableStateOf(false); private set
    private fun answered(yes: Boolean) { if (noServer == yes) noServer = !yes }
    /** Back to home when it answers again, over to away when it stops, and whether anything answers at all. */
    suspend fun lookAtWay() {
        if (choose(afterLoss = noServer)) changes++
        val now = server
        val yes = withContext(Dispatchers.IO) { there(now) }
        if (now != server) return
        if (onCopy) { if (yes && !Lock.keepOffline) { reload(); changes++ }; return } // it is back: the real answers again, and the copy catches up
        val was = noServer; answered(yes); if (was && yes) { changes++; Kept.later() } // it is back: the pages ask again
        else if (yes) Kept.sometimes() // open or playing for a while: the phone's copy is kept up
        if (!yes && me?.optBoolean("signedIn") == true && me?.optBoolean("locked") != true && enterCopy()) changes++ // gone: what the phone kept, from here on
    }
    fun between(code: Int) = code in 502..504 || code in 520..524
    private var lostAt = 0L
    /** An address stopped answering: try the other one, and let the pages load again. */
    fun lost() = scope.launch {
        val now = android.os.SystemClock.elapsedRealtime()
        if (now - lostAt < 8000) return@launch
        lostAt = now
        if (choose(afterLoss = true)) changes++
    }
    /** What answers at an address, in plain words, before it is saved. Not on the main thread. */
    fun tryOut(base: String): JSONObject {
        val u = base.toHttpUrlOrNull() ?: return obj("ok" to false, "why" to "That address isn’t valid.")
        val why = runCatching { quick.newCall(Request.Builder().url("$base/healthz").build()).execute().use { r -> when {
            r.header("X-Plex-Protocol") != null || u.port == 32400 -> "That’s Plex’s address, not Frontarr’s. Frontarr usually answers on port 8788."
            r.code != 200 || r.body?.string()?.trim() != "ok" -> "Something answers there, but it isn’t Frontarr."
            cookie.isNotEmpty() && me?.optBoolean("signedIn") == true && !mine(base) -> "That’s another Frontarr server, so you’d sign in again there."
            else -> ""
        } } }.getOrElse { if (u.port == 32400) "No answer from there. Port 32400 is Plex’s; Frontarr usually answers on 8788." else "No answer from there." }
        return obj("ok" to why.isEmpty(), "why" to why.ifEmpty { "Works" })
    }
    /** The two addresses from before the last change. */
    val addressesBefore: Pair<String, String>? get() = if (prefs.contains("homeBefore")) (prefs.getString("homeBefore", "") ?: "") to (prefs.getString("awayBefore", "") ?: "") else null
    /** New addresses for the server in use. One that doesn't answer right now is kept as well; the one in use stays while it is still one of the two. */
    suspend fun keepAddresses(h: String, a: String): String? {
        val was = home to away
        if (was == h to a) return null
        // Kept first: the page draws itself again as soon as the addresses change, and Put back has to be there then.
        val older = addressesBefore
        prefs.edit().putString("homeBefore", was.first).putString("awayBefore", was.second).apply()
        if (server != h && server != a) connect(h, a)?.let { p ->
            prefs.edit().apply { if (older != null) putString("homeBefore", older.first).putString("awayBefore", older.second) else remove("homeBefore").remove("awayBefore") }.apply()
            return p
        }
        else {
            home = h; away = a; prefs.edit().putString("home", h).putString("away", a).apply()
            if (choose()) { reload(); changes++ }
        }
        return null
    }
    /** Starts using these addresses. Returns what went wrong, if anything did; then nothing has changed. */
    suspend fun connect(h: String, a: String): String? {
        val was = listOf(home, away, cookie, server)
        val known = withContext(Dispatchers.IO) { listOf(h, a).any { it.isNotEmpty() && mine(it) } }
        home = h; away = a
        if (!known) cookie = "" // another server, so another sign-in
        server = if (h.isNotEmpty() && (a.isEmpty() || withContext(Dispatchers.IO) { there(h) })) h else a
        me = null
        reload()
        val p = problem
        if (p != null) { home = was[0]; away = was[1]; cookie = was[2]; server = was[3]; problem = null; return p }
        which = "auto"
        prefs.edit().putString("which", "auto").putString("home", h).putString("away", a).putString("cookie", cookie).putString("server", server).apply()
        return null
    }
    /** True when this account's own Frontarr was found at a new address on this network. */
    suspend fun findAgain(): Boolean {
        val old = home.toHttpUrlOrNull() ?: return false
        if (old.isHttps || away.isNotEmpty() || cookie.isEmpty()) return false
        val was = server
        val a = look(old.port) { mine(it) } ?: return false
        if (server != was) return false // another address was entered meanwhile
        home = a; prefs.edit().putString("home", a).apply()
        connectTo(a); return true
    }
    private fun ByteArray.hex() = joinToString("") { "%02x".format(it) }
    /** For the page that asks for an address: any Frontarr on this network. */
    suspend fun findAny(): String? = look(8788) { plain("$it/healthz")?.trim() == "ok" }

    private var searchedAt = -1_000_000L
    suspend fun load() {
        problem = null
        try {
            choose()
            try { loadOnce() } catch (e: Failure) {
                if (!e.offline) throw e
                // What the phone kept is shown at once (Kept.kt); the search for a new address goes on behind it, now and then.
                if (onCopy || me == null && Kept.ready) {
                    if (!onCopy) { Lock.noServer(); problem = e.message }
                    val now = android.os.SystemClock.elapsedRealtime()
                    if (now - searchedAt > 300_000) { searchedAt = now; scope.launch { if (findAgain()) { reload(); changes++ } } }
                    return
                }
                if (!findAgain()) throw e; loadOnce()
            }
        } catch (e: IOException) { if (onCopy) return; if (me == null) Lock.noServer(); problem = e.message }
    }
    private suspend fun loadOnce() {
            withContext(Dispatchers.IO) { runCatching { http.newCall(Request.Builder().url("$server/themes.json").build()).execute().use { if (it.code == 200) readThemes(JSONArray(it.body!!.string())) } } }
            var m = call("GET", "me", direct = true) as? JSONObject ?: JSONObject()
            if (!m.has("signedIn")) throw notFrontarr
            onCopy = false // the server answers: no more from the copy
            if (Lock.read(m) || m.optBoolean("locked") && !Lock.shut) m = get("me")
            if (m.optBoolean("signedIn") && !m.optBoolean("locked")) menu = runCatching { get("smart") }.getOrDefault(JSONObject())
            device = runCatching { get("accounts") }.getOrDefault(JSONObject()) // nothing from a server from before accounts
            me = m
            if (Downloads.opened) Downloads.signedIn(m) // whose downloads show, before anything of theirs is sent
            if (m.optBoolean("backtrackarr")) { Center.refresh(); Shelf.refresh() } else { Center.info = JSONObject(); Shelf.libraries = listOf() }
    }
    /** Runs something and says what went wrong, if anything did. */
    fun run(then: () -> Unit = {}, f: suspend () -> Unit) = scope.launch { if (attempt(f)) then() }
    suspend fun attempt(f: suspend () -> Unit): Boolean = try { f(); true } catch (e: CancellationException) { throw e } catch (e: Exception) { if ((e as? Failure)?.locked != true) notice = e.message ?: "That didn’t work."; false }

    // ---- preferences, shared with every Frontarr app ----
    var settings by mutableStateOf(JSONObject())
    fun keep(k: String, v: Any?) {
        val p = settings.copy().put(k, v)
        settings = p
        saving?.cancel()
        saving = scope.launch { delay(400); attempt { post("prefs", p) } }
    }
    /** Settings belong to the account; another device may have changed them. */
    fun refreshSettings() = scope.launch {
        if (choose()) { if (me?.optBoolean("signedIn") != true) reload(); changes++ }
        if (me?.optBoolean("signedIn") != true || saving?.isActive == true) return@launch
        val m = try { get("me") } catch (e: IOException) {
            if ((e as? Failure)?.offline == true && findAgain()) changes++
            return@launch
        }
        if (m.optBoolean("locked")) { Lock.refused(); return@launch }
        val p = m.optJSONObject("prefs") ?: return@launch
        if (saving?.isActive != true && p.toString() != settings.toString()) settings = p
        if (!onCopy && saving?.isActive != true) menuCarry() // the server has just answered with this person's settings
    }
    fun mark(key: String, w: Boolean) = run({ changes++ }) { post("watched/$key", "watched" to w) }
    /** Off Up next until something newer happens there: more of it is watched, or a new episode arrives. */
    fun notNow(c: Card) = run({ notice = "${c.heading} is off Up next for now."; changes++ }) { call("DELETE", "upnext/${c.key}") }
    /** Off this person's Continue rows (and Plex's own Continue watching) until it's played again. */
    fun dropContinue(c: Card) = run({ notice = "${c.title} is off Continue until you play it again."; changes++ }) { call("DELETE", "continue/${c.key}") }
}

/**
 * What each Audiobookshelf library is called in the menu and on its page, given the Plex libraries' names.
 * Its own name while that is free. When a Plex library has the name already: just "Audiobookshelf" if it is
 * the only one that clashes, and "Audiobookshelf: <name>" when several do. Nothing in brackets.
 */
fun shelfTitles(plex: List<String>, names: List<String>): List<String> {
    val taken = plex.map { it.lowercase() }.toSet(); val low = names.map { it.lowercase() }
    val alone = low.count { it in taken } == 1 && "audiobookshelf" !in taken && "audiobookshelf" !in low
    return names.mapIndexed { i, n -> if (low[i] !in taken) n else if (alone) "Audiobookshelf" else "Audiobookshelf: $n" }
}

data class Place(val id: String, val title: String, val library: JSONObject? = null, val kind: String = "", val list: Int? = null)
fun allPlaces(): List<Place> {
    val me = Api.me ?: return listOf()
    val order = listOf("movie", "show", "artist", "audiobook", "photo")
    val out = mutableListOf(Place("home", "Home"), Place("search", "Search"), Place("downloads", "Downloads"))
    out += me.list("sections").sortedBy { order.indexOf(it.s("kind")).let { i -> if (i < 0) 9 else i } }.map { Place("lib" + it.s("id"), it.s("title"), it) }
    shelfTitles(me.list("sections").map { it.s("title") }, Shelf.libraries.map { it.s("name") }).forEachIndexed { i, t -> out += Place("abs" + Shelf.libraries[i].s("id"), t) }
    if (me.optBoolean("live")) out += Place("live", "Live TV")
    if (me.optBoolean("live") && me.optBoolean("dvr", true)) out += Place("dvr", "DVR") // an older server doesn't say
    if (me.optBoolean("backtrackarr")) out += Place("foryou", "For you")
    if (Center.notices) out += Place("notices", "Notices" + Center.info.optInt("unread").let { if (it > 0) " ($it)" else "" })
    if (Center.requests) out += Place("requests", "Requests")
    out += listOf(Place("watchlist", "Watchlist"), Place("smart", "Smart lists"), Place("fixed", "Playlists"), Place("collection", "Collections"))
    if (me.optBoolean("owner") && me.optBoolean("backtrackarr")) out += listOf(Place("bt/history", "History"), Place("bt/calendar", "Calendar"), Place("bt/year", "Year in BackTrackarr"))
    if (me.optBoolean("owner")) out += listOf(Place("arr", "Connections"), Place("apps", "Queue and calendar"), Place("checkup", "Checkup"))
    if (me.optBoolean("backtrackarr") && me.optBoolean("reports", true)) out += Place("reports", "Reports")
    // With no server, only what the phone kept is offered.
    if (!Api.onCopy) out += listOf(Place("together", "Watch together"), Place("remote", "Remote"))
    if (me.optBoolean("owner")) out += listOf(Place("activity", "Activity"), Place("libraries", "Libraries"), Place("hooks", "Webhooks"))
    if (!Api.onCopy) out += Place("year", "Your year")
    out += Place("settings", "Settings")
    val side = Api.settings.optJSONObject("side") ?: JSONObject()
    // Lists pinned from their page, in any Frontarr app.
    side.list("pins").forEach { p -> p.s("id").substringAfterLast(':').toIntOrNull()?.let { out += Place(p.s("id"), p.s("title"), list = it) } }
    // In the menu's order: its groups one after the other (MenuGroups), each in the order this person chose.
    val names = side.optJSONObject("names") ?: JSONObject(); val by = out.associateBy { it.id }
    return menuLayout(out).all.mapNotNull { by[it.first] }.map { if (names.s(it.id).isEmpty()) it else it.copy(title = names.s(it.id)) }
}
fun menuEntry(p: Place) = MenuGroups.Entry(p.id, p.list != null, p.kind, p.library?.let { it.s("kind").ifEmpty { it.s("type") } } ?: "")
/** The menu as it is laid out for this person: top, groups, bottom and what is hidden (MenuGroups). */
fun menuLayout(all: List<Place> = allPlaces()): MenuGroups.Layout {
    val side = Api.settings.optJSONObject("side") ?: JSONObject()
    return MenuGroups.layout(all.map(::menuEntry), side.strings("order"), side.strings("hidden"), Api.me?.optBoolean("owner") == true, menuShut(), sideInto(side), side.strings("groups"))
}
/** Which group each moved entry was put into (entry id to group id), as the person saved it. */
fun sideInto(side: JSONObject): Map<String, String> = side.optJSONObject("into")?.let { o -> o.keys().asSequence().associateWith { o.optString(it) } } ?: mapOf()
fun places(): List<Place> { val all = allPlaces(); val h = menuLayout(all).hidden; return all.filter { it.id !in h } }

fun clock(ms: Long): String { val t = maxOf(0, ms / 1000); return if (t >= 3600) "%d:%02d:%02d".format(t / 3600, t / 60 % 60, t % 60) else "%d:%02d".format(t / 60, t % 60) }
fun length(ms: Long): String { val m = (ms + 30000) / 60000; return if (ms <= 0) "" else if (m >= 60) "${m / 60} h ${m % 60} min" else "$m min" }
fun count(n: Int, one: String) = "%,d %s%s".format(n, one, if (n == 1) "" else "s")
fun newSession() = UUID.randomUUID().toString()
