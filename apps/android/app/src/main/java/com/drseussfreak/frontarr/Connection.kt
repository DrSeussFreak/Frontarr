package com.drseussfreak.frontarr

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.wifi.WifiManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

/**
 * The optional "Home Wi-Fi" names. Only a hint for which address to try first:
 * an address still has to prove itself. The names stay on this device.
 */
object HomeWifi {
    enum class Place { HOME, ELSEWHERE, UNKNOWN }
    private lateinit var app: Context
    fun attach(c: Context) { app = c.applicationContext }
    var names: List<String>
        get() = list(Api.prefs.getString("homeWifi", "") ?: "")
        set(v) { Api.prefs.edit().putString("homeWifi", v.joinToString(",")).apply() }
    fun list(typed: String) = typed.split(",").map { it.trim() }.filter { it.isNotEmpty() }.distinct()
    /** The Wi-Fi in use, or nothing when Android won't say: it needs precise location, and location switched on. */
    @Suppress("DEPRECATION")
    fun current(): String? = runCatching {
        if (app.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) != PackageManager.PERMISSION_GRANTED) return null
        (app.getSystemService(Context.WIFI_SERVICE) as WifiManager).connectionInfo?.ssid?.removeSurrounding("\"")?.takeIf { it.isNotEmpty() && it != WifiManager.UNKNOWN_SSID }
    }.getOrNull()
    /** Where this device seems to be, and a word for the network it is on. */
    fun place(): Pair<Place, String> {
        val known = names
        if (known.isEmpty() || !::app.isInitialized) return Place.UNKNOWN to ""
        val cm = app.getSystemService(ConnectivityManager::class.java)
        val on = runCatching { cm.getNetworkCapabilities(cm.activeNetwork) }.getOrNull() ?: return Place.UNKNOWN to ""
        return when {
            // A VPN can run at home as well: the named Wi-Fi still means home.
            on.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) && current() in known -> Place.HOME to "wifi:${current()}"
            // Otherwise a VPN or a cable may well lead home, whatever the Wi-Fi is called.
            on.hasTransport(NetworkCapabilities.TRANSPORT_VPN) || on.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> Place.UNKNOWN to ""
            on.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> Place.ELSEWHERE to "mobile"
            else -> current()?.let { (if (it in known) Place.HOME else Place.ELSEWHERE) to "wifi:$it" } ?: (Place.UNKNOWN to "")
        }
    }
}

/** Frontarr's own two addresses and the Home Wi-Fi, as text with Change, so a stray tap changes nothing. */
@Composable
fun FrontarrAddresses(pad: Modifier) {
    var changing by remember { mutableStateOf(false) }; var back by remember { mutableStateOf(false) }
    var wifi by remember { mutableStateOf(HomeWifi.names) }
    val before = Api.addressesBefore?.takeIf { it != Api.home to Api.away }
    Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp)) {
        Head("Frontarr addresses", pad)
        Dim("Where this device finds Frontarr. Home is used when it answers, away everywhere else. It switches by itself.")
        listOf("Home" to Api.home, "Away" to Api.away).forEach { (name, a) ->
            Column { Text(name + if (a.isNotEmpty() && a == Api.server) " · in use" else "", fontWeight = FontWeight.Bold); Dim(a.ifEmpty { "Not set" }) }
        }
        Column { Text("Home Wi-Fi", fontWeight = FontWeight.Bold); Dim(wifi.joinToString(", ").ifEmpty { "Not set" }) }
        if (Api.home.isNotEmpty() && Api.away.isNotEmpty()) Choice("Use", listOf("auto" to "Automatic", "home" to "Home only", "away" to "Away only"), Api.which, show = true) { Api.pick(it) }
        Row(Modifier, Arrangement.spacedBy(8.dp)) {
            OutlinedButton({ changing = true }, Modifier.focusRing()) { Text("Change") }
            if (before != null) TextButton({ back = true }, Modifier.focusRing()) { Text("Put back") }
        }
    }
    if (changing) FrontarrAddressEditor { changing = false; wifi = HomeWifi.names }
    if (back && before != null) AlertDialog({ back = false }, {
        TextButton({ back = false; Api.scope.launch { Api.notice = Api.keepAddresses(before.first, before.second) ?: "Put back." } }) { Text("Put back") }
    }, dismissButton = { TextButton({ back = false }) { Text("Cancel") } }, title = { Text("Put back the addresses from before the last change?") },
        text = { Text("Home: ${before.first.ifEmpty { "not set" }}\nAway: ${before.second.ifEmpty { "not set" }}") })
}

/** Fills in http://, Frontarr's port and https://; drops spaces and a last slash. */
internal fun cleanAddress(typed: String, away: Boolean): String {
    val a = typed.filterNot { it.isWhitespace() }.trimEnd('/')
    if (a.isEmpty() || "://" in a) return a
    if (away) return "https://$a"
    return if (Regex(":\\d+$").containsMatchIn(a) || "/" in a) "http://$a" else "http://$a:8788"
}

/** Nothing changes until Save, which first tries each address and says next to it what's wrong. */
@Composable
private fun FrontarrAddressEditor(close: () -> Unit) {
    var home by remember { mutableStateOf(Api.home) }; var away by remember { mutableStateOf(Api.away) }; var wifi by remember { mutableStateOf(HomeWifi.names.joinToString(", ")) }
    var h by remember { mutableStateOf<JSONObject?>(null) }; var a by remember { mutableStateOf<JSONObject?>(null) }
    var problem by remember { mutableStateOf("") }; var wifiNote by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }; var anyway by remember { mutableStateOf(false) }
    val c = LocalContext.current
    fun useCurrent() {
        val n = HomeWifi.current()
        if (n == null) wifiNote = "Android didn’t tell the Wi-Fi’s name. It only does with precise location allowed for Frontarr and location switched on. You can type the name instead, but Frontarr can only use it with that allowed."
        else { wifiNote = ""; wifi = (HomeWifi.list(wifi) + n).distinct().joinToString(", ") }
    }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { useCurrent() }
    fun typed() { h = null; a = null; problem = ""; anyway = false }
    suspend fun store() {
        Api.keepAddresses(home, away)?.let { problem = it; return }
        HomeWifi.names = HomeWifi.list(wifi)
        Api.notice = "Saved."; close()
    }
    suspend fun test() {
        home = cleanAddress(home, false); away = cleanAddress(away, true); anyway = false
        if (home.isEmpty() && away.isEmpty()) { problem = "Give at least one address."; return }
        if (away.isNotEmpty() && !away.startsWith("https://")) { a = obj("ok" to false, "why" to "The away address has to start with https://, so nobody on the way can read your sign-in."); problem = "Not saved."; return }
        withContext(Dispatchers.IO) { h = home.takeIf { it.isNotEmpty() }?.let(Api::tryOut); a = away.takeIf { it.isNotEmpty() }?.let(Api::tryOut) }
        if (listOfNotNull(h, a).all { it.optBoolean("ok") }) store()
        else { anyway = true; problem = "Not saved yet: one address doesn’t work from here right now. If you’re sure it’s right, for example your home address while you’re out, save it anyway." }
    }
    // Not tied to this window: signing in again closes it before the work is done.
    fun go(f: suspend () -> Unit) { busy = true; problem = ""; Api.scope.launch { try { f() } finally { busy = false } } }
    Dialog({ if (!busy) close() }) {
        Surface(Modifier.border(1.dp, MaterialTheme.colorScheme.outlineVariant, MaterialTheme.shapes.large), shape = MaterialTheme.shapes.large) {
            Column(Modifier.verticalScroll(rememberScrollState()).padding(20.dp), Arrangement.spacedBy(10.dp)) {
                Head("Frontarr addresses")
                Dim("One of the two is enough. Nothing changes until you save.")
                AddressBox("Home address", home, "192.168.1.20 or http://192.168.1.20:8788", h, !busy) { home = it; typed() }
                AddressBox("Away address", away, "frontarr.example.com or https://frontarr.example.com", a, !busy) { away = it; typed() }
                OutlinedTextField(wifi, { wifi = it }, Modifier.fillMaxWidth(), enabled = !busy, label = { Text("Home Wi-Fi (optional)") }, singleLine = true,
                    supportingText = { Text("The name of your Wi-Fi at home; several with commas between. On it, home is tried first and for longer. On another Wi-Fi or mobile data, away is used at once. The name stays on this device.") })
                OutlinedButton({
                    if (c.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED) useCurrent()
                    else ask.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
                }, Modifier.focusRing(), enabled = !busy) { Text("Use the one I’m on now") }
                Dim("Android asks for your location here, because a Wi-Fi’s name can tell where you are. Frontarr only reads the name.")
                if (wifiNote.isNotEmpty()) Text(wifiNote, color = MaterialTheme.colorScheme.error)
                if (problem.isNotEmpty()) Text(problem, color = MaterialTheme.colorScheme.error)
                Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp, Alignment.End), Alignment.CenterVertically) {
                    TextButton(close, Modifier.focusRing(), enabled = !busy) { Text("Cancel") }
                    if (anyway && !busy) TextButton({ go { store() } }, Modifier.focusRing()) { Text("Save anyway") }
                    Button({ go { test() } }, Modifier.focusRing(), enabled = !busy) { Text(if (busy) "Trying…" else "Save") }
                }
            }
        }
    }
}
