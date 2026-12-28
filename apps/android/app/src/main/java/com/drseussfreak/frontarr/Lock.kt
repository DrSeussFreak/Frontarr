package com.drseussfreak.frontarr

import android.content.Context
import android.hardware.biometrics.BiometricManager
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.os.SystemClock
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.json.JSONObject
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.SecureRandom
import java.security.Signature
import java.security.spec.ECGenParameterSpec
import java.util.UUID
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.PBEKeySpec
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * The lock on an account: a PIN or password on top of the Plex sign-in, with
 * a fingerprint or face as a quicker way in. Off unless someone turns it on.
 * The server keeps the door and refuses everything while it's shut (lock.go);
 * this asks for it and says when nobody is here any more.
 *
 * With the server out of reach, a locked app still opens its downloads, and
 * nothing else, after a local unlock: the fingerprint, or the PIN or password
 * checked against a slow salted hash kept on this device since the server last
 * accepted it, with the same growing waits. A device where it was never typed
 * has no such hash and needs the server once. When the server is back it is
 * asked to unlock with what was typed, or the app asks again.
 */
object Lock {
    /** What the server says about the lock; null without one. */
    var info by mutableStateOf<JSONObject?>(null); private set
    /** Nothing of Frontarr shows, only the way in. */
    var shut by mutableStateOf(false); private set
    /** The server refuses this sign-in. While something downloads, an app left alone shuts its screen first and the server's door when that's done. */
    var serverShut = false; private set
    /** Signing in to Plex again, to take a forgotten lock off. */
    var forgetting by mutableStateOf(false)
    var settings by mutableStateOf(false)

    /** What this device remembers of the lock, one per person, for when the server can't be reached. */
    data class Kept(val kind: String = "pin", val open: Boolean = true, val away: Int = 15, val danger: Boolean = true, val set: Long = 0, val salt: String = "", val hash: String = "",
        val alias: String = "", val keyId: String = "", val fails: Int = 0, val wait: Long = 0, val shut: Boolean = true, val seen: Long = 0) {
        fun json() = obj("kind" to kind, "open" to open, "away" to away, "danger" to danger, "set" to set, "salt" to salt, "hash" to hash, "alias" to alias, "keyId" to keyId, "fails" to fails, "wait" to wait, "shut" to shut, "seen" to seen)
    }
    private fun JSONObject.kept() = Kept(s("kind"), optBoolean("open", true), optInt("away"), optBoolean("danger", true), optLong("set"), s("salt"), s("hash"), s("alias"), s("keyId"), optInt("fails"), optLong("wait"), optBoolean("shut", true), optLong("seen"))
    private val store get() = Downloads.context().getSharedPreferences("lock", Context.MODE_PRIVATE)
    private var now by mutableStateOf<Kept?>(null)
    var who by mutableStateOf(""); private set
    var kept: Kept?
        get() = now
        set(v) { now = v; store.edit().apply { if (v == null) remove("of:$who") else putString("of:$who", v.json().toString()) }.commit() }
    private fun turnTo(name: String) {
        who = name; store.edit().putString("who", name).apply()
        now = runCatching { JSONObject(store.getString("of:$name", "")!!).kept() }.getOrNull()
    }

    val on get() = info?.optBoolean("on") == true
    val word get() = if ((info?.s("kind")?.ifEmpty { null } ?: kept?.kind) == "password") "password" else "PIN"
    /** The server couldn't be reached. */
    val offline get() = Api.me == null && Api.problem != null || Api.onCopy
    val needsProof get() = on && kept?.danger != false && SystemClock.elapsedRealtime() - provedAt > 9 * 60_000
    private var provedAt = Long.MIN_VALUE / 2
    private var lastUse = SystemClock.elapsedRealtime()
    private var lastWatched = Long.MIN_VALUE / 2
    /** The server knows the app was opened. */
    private var told = false
    private var tellLater = false
    /** Shut by this app, which only an unlock undoes: the server may not have heard yet. */
    private var closedHere = false
    private var openedHere = false
    /** What was typed while the server was away, to unlock it with when it's back. In memory only. */
    private var spare: String? = null
    private var loop: Job? = null
    private var activity: java.lang.ref.WeakReference<MainActivity>? = null

    /** The app's window is made: opened anew, unless Android only rebuilt it. */
    fun attach(a: MainActivity, again: Boolean) {
        activity = java.lang.ref.WeakReference(a)
        if (loop != null && again) return
        if (loop == null) turnTo(store.getString("who", "") ?: "")
        told = false
        kept?.let { k -> if (k.shut) closedHere = true; if (k.shut || k.open || late(k)) { shut = true; openedHere = false; spare = null } }
        if (loop == null) loop = Api.scope.launch { while (true) { delay(10_000); look() } }
    }
    private fun late(k: Kept) = k.away > 0 && System.currentTimeMillis() - k.seen > k.away * 60_000L

    // ---- when it shuts ----

    /** Somebody is here, or something plays. */
    fun used(watching: Boolean = false) {
        // Coming back after the time was up isn't being here all along.
        look()
        if (shut) return
        lastUse = SystemClock.elapsedRealtime()
        if (watching) lastWatched = lastUse
        kept?.let { if (System.currentTimeMillis() - it.seen > 20_000) kept = it.copy(seen = System.currentTimeMillis()) }
    }
    fun look() {
        if (Sound.playing) lastUse = SystemClock.elapsedRealtime()
        if (tellLater && !Downloads.waiting()) { tellLater = false; tell() }
        val away = kept?.away ?: return
        if (!shut && away > 0 && SystemClock.elapsedRealtime() - lastUse > away * 60_000L) close()
    }
    /** Shuts it now. */
    fun close() {
        val k = kept ?: return
        shut = true; closedHere = true; openedHere = false; spare = null; provedAt = Long.MIN_VALUE / 2
        kept = k.copy(shut = true)
        Sound.controller?.pause()
        if (Downloads.waiting()) tellLater = true else tell()
    }
    private fun tell() { serverShut = true; Api.scope.launch { runCatching { Api.post("lock/now", "opened" to false) } } }
    /** The server said it's locked. */
    fun refused() {
        serverShut = true
        // Opened without the server, which is back now: Api.load asks it, when nothing plays.
        if (openedHere || shut) return
        shut = true; kept = kept?.copy(shut = true)
        Sound.controller?.pause()
        Api.scope.launch { Api.me?.let { read(it) } }
    }
    /** Nothing answered. What was shut before stays shut, also after signing out. */
    fun noServer() { if (!openedHere && kept?.let { it.shut || late(it) } == true) shut = true }
    /** A film from this device is playing after an unlock without the server: leave it alone. */
    val keepOffline get() = openedHere && SystemClock.elapsedRealtime() - lastWatched < 30_000

    /** Reads the lock of whoever is signed in. True when that opened the server again by itself. */
    suspend fun read(m: JSONObject): Boolean {
        val name = m.s("name")
        if (!m.optBoolean("signedIn") || name.isEmpty()) { info = null; shut = false; serverShut = false; kept = kept?.copy(shut = true); openedHere = false; spare = null; return false }
        if (name != who) { turnTo(name); closedHere = false; openedHere = false; spare = null; provedAt = Long.MIN_VALUE / 2 }
        var i = try {
            val first = Api.get("lock")
            // Once each time the app opens: the lock may be one that asks then.
            if (first.optBoolean("on") && !told && Api.post("lock/now", "opened" to true).optBoolean("locked") && !first.optBoolean("locked")) Api.get("lock") else first
        } catch (e: java.io.IOException) {
            // An older server has no locks. Any other trouble leaves things as they are.
            if (m.optBoolean("locked")) { shut = true; serverShut = true }
            else if ((e as? Failure)?.code == 404) { info = null; shut = false; serverShut = false; kept = null }
            return false
        }
        told = true
        info = i
        if (!i.optBoolean("on")) { shut = false; closedHere = false; serverShut = false; tellLater = false; kept?.let { drop(it.alias); kept = null }; return false }
        val w = i.optJSONObject("when") ?: JSONObject()
        var k = (kept ?: Kept()).copy(kind = i.s("kind").ifEmpty { "pin" }, open = w.optBoolean("open", true), away = w.optInt("away", 15), danger = w.optBoolean("danger", true))
        if (k.set != i.optLong("set")) k = k.copy(set = i.optLong("set"), salt = "", hash = "") // it was changed: the old one is no use here
        if (k.keyId.isNotEmpty() && i.list("keys").none { it.s("id") == k.keyId }) { drop(k.alias); k = k.copy(alias = "", keyId = "") }
        kept = k
        if (i.optBoolean("proved") && provedAt < 0) provedAt = SystemClock.elapsedRealtime()
        if (!i.optBoolean("locked")) { serverShut = false; if (!closedHere) opened(false); return false }
        serverShut = true; closedHere = false
        val s = spare
        if (openedHere && s != null && runCatching { unlock(s) }.isSuccess) return true
        openedHere = false; spare = null; shut = true
        return false
    }

    // ---- opening ----

    private fun opened(proved: Boolean) {
        shut = false; closedHere = false; lastUse = SystemClock.elapsedRealtime()
        if (proved) provedAt = lastUse
        kept = kept?.copy(shut = false, seen = System.currentTimeMillis())
    }
    private suspend fun done() { Downloads.go(); reload(); Api.changes++ }
    /** With the PIN or password: the server's word, or this device's when the server can't be reached. */
    suspend fun enter(s: String) {
        if (!offline) try { unlock(s); done(); return } catch (e: Failure) { if (!e.offline) throw e; enterHere(s); alone(e); return }
        enterHere(s)
    }
    private fun alone(e: Failure) { Api.me = null; Api.problem = e.message }
    private suspend fun unlock(s: String) {
        Api.post("lock/unlock", "secret" to s)
        keep(s); in_()
    }
    /** Whoever unlocks has also said who is watching. */
    private fun in_() { serverShut = false; tellLater = false; openedHere = false; spare = null; Api.opened = true; opened(true) }
    private suspend fun slow(s: String, salt: ByteArray): ByteArray = withContext(Dispatchers.Default) {
        SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(PBEKeySpec(s.toCharArray(), salt, 600_000, 256)).encoded
    }
    private fun b64(b: ByteArray) = Base64.encodeToString(b, Base64.NO_WRAP)
    private suspend fun keep(s: String) {
        val salt = ByteArray(16).also { SecureRandom().nextBytes(it) }; val hash = slow(s, salt)
        kept = kept?.copy(salt = b64(salt), hash = b64(hash), fails = 0, wait = 0)
    }
    private suspend fun enterHere(s: String) {
        val k = kept
        if (k == null || k.hash.isEmpty()) throw Failure("Your $word hasn’t been typed on this device yet, so it can’t be checked without the server. Unlock once while connected.")
        val left = (k.wait - System.currentTimeMillis() + 999) / 1000
        // A clock set far back can't make the wait longer than it ever is.
        if (left in 1..3600) throw Failure("Too many wrong tries. Wait ${if (left < 90) "$left seconds" else "${(left + 59) / 60} minutes"}.")
        val n = k.fails + 1
        // Counted before it's looked at, so closing the app doesn't undo it.
        kept = k.copy(fails = n, wait = if (n >= 5) System.currentTimeMillis() + minOf(30_000L shl minOf(n - 5, 10), 3_600_000L) else 0)
        if (!java.security.MessageDigest.isEqual(slow(s, Base64.decode(k.salt, Base64.NO_WRAP)), Base64.decode(k.hash, Base64.NO_WRAP))) throw Failure("That $word isn’t right.")
        kept = kept?.copy(fails = 0, wait = 0)
        openedHere = true; spare = s; Api.opened = true
        opened(false)
    }

    // ---- fingerprint and face ----

    /** This device has a fingerprint or face set up that is good enough to hold a key. */
    val canUseFinger: Boolean get() = Build.VERSION.SDK_INT >= 30 && runCatching {
        Downloads.context().getSystemService(BiometricManager::class.java).canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_STRONG) == BiometricManager.BIOMETRIC_SUCCESS }.getOrDefault(false)
    /** It is set up here for this person. */
    val hasFinger get() = !kept?.alias.isNullOrEmpty() && canUseFinger
    private fun drop(alias: String) { if (alias.isNotEmpty()) runCatching { KeyStore.getInstance("AndroidKeyStore").apply { load(null) }.deleteEntry(alias) } }

    /** Makes a key in the phone's own safe that only works after a finger or face it knows now, and gives the server its public half. */
    suspend fun addFinger(current: String) {
        if (Build.VERSION.SDK_INT < 30) return
        val alias = "frontarr-lock-" + UUID.randomUUID()
        val pair = withContext(Dispatchers.Default) {
            KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, "AndroidKeyStore").apply {
                initialize(KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_SIGN).setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1")).setDigests(KeyProperties.DIGEST_SHA256)
                    .setUserAuthenticationRequired(true).setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG).setInvalidatedByBiometricEnrollment(true).build())
            }.generateKeyPair()
        }
        val id = try { Api.post("lock/key", "current" to current, "name" to "Fingerprint or face on ${Tracked.deviceName()}", "public" to b64(pair.public.encoded)).s("id") } catch (e: Exception) { drop(alias); throw e }
        kept?.let { drop(it.alias); kept = it.copy(alias = alias, keyId = id) }
        keep(current)
        Api.me?.let { read(it) }
    }
    /** Asks for the finger or face and signs with the key it opens. Null when the person turned to the PIN. */
    private suspend fun sign(data: ByteArray, why: String): ByteArray? {
        val a = activity?.get(); val k = kept
        if (Build.VERSION.SDK_INT < 30 || a == null || k == null || k.alias.isEmpty()) throw Failure("Use your $word.")
        val changed = "Fingers or faces on this device have changed since this was set up. Use your $word, then set it up again."
        val s = try {
            val key = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }.getKey(k.alias, null) as? PrivateKey ?: throw KeyPermanentlyInvalidatedException()
            Signature.getInstance("SHA256withECDSA").apply { initSign(key) }
        } catch (e: KeyPermanentlyInvalidatedException) { drop(k.alias); kept = k.copy(alias = ""); throw Failure(changed) }
        catch (e: java.security.GeneralSecurityException) { throw Failure("That didn’t work. Use your $word.") }
        return suspendCancellableCoroutine { c ->
            val stop = CancellationSignal(); c.invokeOnCancellation { stop.cancel() }
            BiometricPrompt.Builder(a).setTitle(why).setNegativeButton("Use $word", a.mainExecutor) { _, _ -> if (c.isActive) c.resume(null) }
                .setAllowedAuthenticators(BiometricManager.Authenticators.BIOMETRIC_STRONG).setConfirmationRequired(false).build()
                .authenticate(BiometricPrompt.CryptoObject(s), stop, a.mainExecutor, object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(r: BiometricPrompt.AuthenticationResult) { if (c.isActive) runCatching { s.update(data); s.sign() }.fold({ c.resume(it) }, { c.resumeWithException(Failure("That didn’t work. Use your $word.")) }) }
                    override fun onAuthenticationError(code: Int, text: CharSequence) {
                        if (!c.isActive) return
                        if (code == BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED || code == BiometricPrompt.BIOMETRIC_ERROR_CANCELED) c.resume(null) else c.resumeWithException(Failure("$text"))
                    }
                })
        }
    }
    /** False when the person would rather type. */
    suspend fun useFinger(why: String = "Unlock Frontarr"): Boolean {
        val away: Failure? = if (offline) null else try {
            val ch = Api.post("lock/challenge").s("challenge")
            val s = sign("frontarr-unlock:$ch".toByteArray(), why) ?: return false
            Api.post("lock/sign", "id" to (kept?.keyId ?: ""), "signature" to b64(s))
            in_(); return true
        } catch (e: Failure) { if (!e.offline) throw e; e }
        // The key only signs after the right finger, so signing anything at all is the proof.
        sign(ByteArray(32).also { SecureRandom().nextBytes(it) }, why) ?: return false
        openedHere = true; Api.opened = true; opened(false)
        away?.let { alone(it) }
        return true
    }
    suspend fun enterWithFinger() { if (useFinger() && !openedHere) done() }

    // ---- once more, before settings, deleting and managing libraries ----

    class Question { val answer = CompletableDeferred<String?>() }
    var question by mutableStateOf<Question?>(null); private set
    var questionNote by mutableStateOf(""); private set
    private var asking: Deferred<Unit>? = null
    suspend fun beforeRisk() { if (needsProof) again() }
    suspend fun again() {
        asking?.takeIf { it.isActive }?.let { return it.await() }
        val t = Api.scope.async {
            if (hasFinger && runCatching { useFinger("Is it you?") }.getOrDefault(false)) return@async
            questionNote = ""
            try {
                while (true) {
                    val q = Question(); question = q
                    val s = q.answer.await() ?: throw Failure("Not without your $word.")
                    try { unlock(s); return@async } catch (e: Failure) { questionNote = e.message ?: "" }
                }
            } finally { question = null }
        }
        asking = t
        t.await()
    }

    // ---- its settings ----

    private suspend fun fresh() { Api.me?.let { read(it) } }
    suspend fun set(kind: String, secret: String, current: String) {
        Api.post("lock/set", "kind" to kind, "secret" to secret, "current" to current)
        fresh(); keep(secret); provedAt = SystemClock.elapsedRealtime()
    }
    suspend fun off(current: String) { Api.post("lock/off", "current" to current); fresh() }
    suspend fun times(open: Boolean, away: Int, danger: Boolean, all: Boolean) { Api.post("lock/when", "open" to open, "away" to away, "danger" to danger, "all" to all); fresh() }
    suspend fun remove(id: String) { Api.post("lock/key/remove", "id" to id); fresh() }
}

/** A field for the PIN or password, dotted out. */
@Composable
private fun SecretField(label: String, value: String, pin: Boolean, modifier: Modifier = Modifier, last: Boolean = false, go: () -> Unit = {}, set: (String) -> Unit) =
    OutlinedTextField(value, set, modifier.widthIn(max = 320.dp).fillMaxWidth(), label = { Text(label) }, singleLine = true, visualTransformation = PasswordVisualTransformation(),
        keyboardOptions = KeyboardOptions(keyboardType = if (pin) KeyboardType.NumberPassword else KeyboardType.Password, imeAction = if (last) ImeAction.Done else ImeAction.Next, autoCorrectEnabled = false),
        keyboardActions = KeyboardActions(onDone = { go() }))

@Composable
fun LockPage() {
    var secret by remember { mutableStateOf("") }; var note by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }
    val focus = remember { FocusRequester() }
    fun go(f: suspend () -> Unit) { if (busy) return; busy = true; note = ""; Api.scope.launch { try { f() } catch (e: CancellationException) { throw e } catch (e: Exception) { note = e.message ?: "That didn’t work." }; secret = ""; busy = false } }
    val unlock = { if (secret.isNotEmpty()) { val s = secret; go { Lock.enter(s) } } }
    LaunchedEffect(Unit) { if (Lock.hasFinger) go { Lock.enterWithFinger() } else runCatching { focus.requestFocus() } }
    // The server may come back while nobody has typed anything.
    val offline = Lock.offline
    LaunchedEffect(offline) { while (offline) { delay(15000); if (!busy && secret.isEmpty() && runCatching { Api.get("me") }.isSuccess) { reload(); break } } }
    val name = Api.person(Api.me?.s("name")?.ifEmpty { null } ?: Lock.who)
    Column(Modifier.fillMaxSize().safeDrawingPadding().verticalScroll(rememberScrollState()).padding(24.dp), Arrangement.spacedBy(14.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Face(name, Api.device.list("accounts").firstOrNull { it.optBoolean("on") }?.s("thumb") ?: "", 72.dp)
        Text(name, Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
        Text(if (offline) "Frontarr is locked, and its server can’t be reached. Unlocking shows what is downloaded here." else "Frontarr is locked.", textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant)
        SecretField(if (Lock.word == "PIN") "PIN" else "Password", secret, Lock.word == "PIN", Modifier.focusRequester(focus), true, unlock) { secret = it }
        if (note.isNotEmpty()) Text(note, color = MaterialTheme.colorScheme.error, textAlign = TextAlign.Center)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(unlock, Modifier.focusRing(), enabled = secret.isNotEmpty() && !busy) { Text("Unlock") }
            if (Lock.hasFinger) OutlinedButton({ go { Lock.enterWithFinger() } }, Modifier.focusRing(), enabled = !busy) { Text("Fingerprint or face") }
        }
        if (offline) TextButton({ Api.scope.launch { reload() } }, Modifier.focusRing()) { Text("Try connecting") }
        else {
            TextButton({ Lock.forgetting = true }, Modifier.focusRing()) { Text("Forgot it?") }
            if (Api.device.list("accounts").any { !it.optBoolean("on") }) { Dim("Or switch to"); Box(Modifier.widthIn(max = 420.dp)) { WhoList(home = false, others = true) {} } }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton({ Api.adding = true }, Modifier.focusRing()) { Text("Add account") }
                OutlinedButton({ Api.signOut() }, Modifier.focusRing()) { Text("Sign out") }
            }
        }
    }
}

/** On top of whatever asked for it. */
@Composable
fun LockQuestion(q: Lock.Question) {
    var secret by remember(q) { mutableStateOf("") }; var busy by remember(q) { mutableStateOf(false) }
    val go = { if (secret.isNotEmpty() && !busy) { busy = true; q.answer.complete(secret) } }
    AlertDialog({ q.answer.complete(null) }, { TextButton(go, Modifier.focusRing(), enabled = secret.isNotEmpty() && !busy) { Text("Go on") } }, dismissButton = { TextButton({ q.answer.complete(null) }, Modifier.focusRing()) { Text("Cancel") } },
        title = { Text("Is it you?") }, text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("Your ${Lock.word} is asked for before settings, deleting and managing libraries.")
                SecretField(if (Lock.word == "PIN") "PIN" else "Password", secret, Lock.word == "PIN", last = true, go = go) { secret = it }
                if (Lock.questionNote.isNotEmpty()) Text(Lock.questionNote, color = MaterialTheme.colorScheme.error)
            }
        })
}

/** Settings and the like: shown once the PIN was given a short while ago, when the lock asks for that. */
@Composable
fun Proved(page: @Composable () -> Unit) {
    var fine by remember { mutableStateOf(!Lock.needsProof) }
    if (fine) return page()
    val ask = { Api.scope.launch { if (runCatching { Lock.beforeRisk() }.isSuccess) fine = true } }
    LaunchedEffect(Unit) { ask() }
    Column(Modifier.fillMaxSize().padding(24.dp), Arrangement.spacedBy(14.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Text("Your ${Lock.word} is asked for before settings and managing libraries.", textAlign = TextAlign.Center)
        Button({ ask() }, Modifier.focusRing()) { Text("Unlock") }
    }
}

@Composable
fun LockSettings(close: () -> Unit) {
    var doing by remember { mutableStateOf("") }; var note by remember { mutableStateOf("") }
    val w = Lock.kept
    var open by remember(w?.open) { mutableStateOf(w?.open ?: true) }; var away by remember(w?.away) { mutableIntStateOf(w?.away ?: 15) }; var danger by remember(w?.danger) { mutableStateOf(w?.danger ?: true) }; var all by remember { mutableStateOf(false) }
    fun run(f: suspend () -> Unit) { note = ""; Api.scope.launch { try { f() } catch (e: CancellationException) { throw e } catch (e: Exception) { note = e.message ?: "That didn’t work." } } }
    LaunchedEffect(Unit) { Api.me?.let { Lock.read(it) } }
    val name = Api.person(Api.me?.s("name") ?: "you")
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text("Lock") }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            when {
                doing.isNotEmpty() -> LockForm(doing) { doing = "" }
                !Lock.on -> {
                    Text("Off. Turned on, Frontarr asks for ${if (Lock.canUseFinger) "a PIN, a password, or your fingerprint or face" else "a PIN or a password"} before anyone can use it as $name, on every device.")
                    Dim("If you forget it, signing in to Plex again takes it off, so it’s only as safe as your Plex sign-in.")
                    Button({ doing = "set" }, Modifier.focusRing()) { Text("Turn on…") }
                }
                else -> {
                    Text("On, with a ${Lock.word}.")
                    Button({ close(); Lock.close() }, Modifier.focusRing()) { Text("Lock now") }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { OutlinedButton({ doing = "set" }, Modifier.focusRing()) { Text("Change…") }; OutlinedButton({ doing = "off" }, Modifier.focusRing()) { Text("Turn off…") } }
                    Head("When it asks on this device")
                    OnOff("When Frontarr opens", open) { open = it }
                    Choice("After being away for", listOf(0, 1, 5, 15, 30, 60, 240, away).distinct().sorted().map { "$it" to if (it == 0) "Never" else if (it == 1) "1 minute" else if (it < 60) "$it minutes" else if (it == 60) "1 hour" else "${it / 60} hours" }, "$away", show = true) { away = it.toInt() }
                    OnOff("Before settings, deleting and managing libraries", danger) { danger = it }
                    Dim("It always asks when someone switches to $name, so nobody else here can.")
                    OnOff("Use these on all my devices", all) { all = it }
                    OutlinedButton({ run { Lock.times(open, away, danger, all); note = "Saved." } }, Modifier.focusRing()) { Text("Save when it asks") }
                    Head("Fingerprint, face and passkeys")
                    if (Lock.canUseFinger && !Lock.hasFinger) OutlinedButton({ doing = "finger" }, Modifier.focusRing()) { Text("Use my fingerprint or face here…") }
                    Lock.info?.list("keys")?.forEach { k -> Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text(k.s("name"), Modifier.weight(1f)); TextButton({ run { Lock.remove(k.s("id")) } }, Modifier.focusRing()) { Text("Remove") } } }
                    Dim("Your ${Lock.word} always works as well. Your finger and face never leave the device. Without a connection, Frontarr opens what is downloaded here after the same question.")
                }
            }
            if (note.isNotEmpty()) Text(note, color = if (note == "Saved.") MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.error)
        }
    })
}

@Composable
private fun OnOff(text: String, on: Boolean, set: (Boolean) -> Unit) = Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) { Text(text, Modifier.weight(1f)); Switch(on, set, Modifier.focusRing().named(text)) }

/** Turn on or change the lock, turn it off, or set the fingerprint up: each takes the PIN or password there is now. */
@Composable
private fun LockForm(what: String, done: () -> Unit) {
    val on = Lock.on
    var kind by remember { mutableStateOf(Lock.info?.s("kind")?.ifEmpty { null } ?: "pin") }
    var now by remember { mutableStateOf("") }; var one by remember { mutableStateOf("") }; var two by remember { mutableStateOf("") }; var note by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }
    fun go() {
        if (busy) return
        if (what == "set" && one != two) { note = "Those two aren’t the same."; return }
        busy = true; note = ""
        Api.scope.launch {
            try { when (what) { "off" -> Lock.off(now); "finger" -> Lock.addFinger(now); else -> Lock.set(kind, one, now) }; done() } catch (e: CancellationException) { throw e } catch (e: Exception) { note = e.message ?: "That didn’t work." }
            busy = false
        }
    }
    Head(if (what == "off") "Turn the lock off?" else if (what == "finger") "Use my fingerprint or face here" else if (on) "Change the lock" else "Turn the lock on")
    if (on) SecretField("Your ${Lock.word} now", now, Lock.word == "PIN", last = what != "set", go = ::go) { now = it }
    if (what == "set") {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { listOf("pin" to "PIN", "password" to "Password").forEach { (k, t) -> FilterChip(kind == k, { kind = k; one = ""; two = "" }, { Text(t) }, Modifier.focusRing()) } }
        SecretField(if (kind == "pin") "New PIN" else "New password", one, kind == "pin") { one = it }
        SecretField("The same again", two, kind == "pin", last = true, go = ::go) { two = it }
        Dim(if (kind == "pin") "4 digits or more. Longer is harder to guess." else "6 characters or more.")
        if (!on) Dim("Your other devices ask for it from now on too. Frontarr apps have to be up to date for that; an older one can only sign out.")
    }
    if (note.isNotEmpty()) Text(note, color = MaterialTheme.colorScheme.error)
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Button({ go() }, Modifier.focusRing(), enabled = !busy) { Text("Go on") }; OutlinedButton(done, Modifier.focusRing()) { Text("Back") } }
}
