package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import org.json.JSONObject

/** Someone to switch to. With a [uuid]: from the Plex Home, not yet used on this device. */
data class Who(val id: Long, val name: String, val thumb: String, val on: Boolean, val pin: Boolean, val uuid: String, val locked: Boolean = false)

/** A person's picture, or their first letter. */
@Composable
fun Face(name: String, thumb: String, size: Dp = 52.dp, ring: Boolean = false) {
    Box(Modifier.size(size).clip(CircleShape).background(MaterialTheme.colorScheme.primary).border(if (ring) 3.dp else 0.dp, if (ring) MaterialTheme.colorScheme.onSurface else Color.Transparent, CircleShape), contentAlignment = Alignment.Center) {
        Text(Api.person(name).take(1).uppercase(), color = MaterialTheme.colorScheme.onPrimary, fontWeight = FontWeight.Bold, fontSize = (size.value * 0.42f).sp)
        if (thumb.isNotEmpty()) AsyncImage(thumb, null, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
    }
}

/**
 * Everyone to choose from: the accounts used on this device, then the rest of
 * the Plex Home. One tap switches; only a Plex Home PIN has to be typed.
 * [done] gets true when someone else is watching now.
 */
@Composable
fun WhoList(home: Boolean = true, others: Boolean = false, done: (Boolean) -> Unit) {
    var list by remember { mutableStateOf<List<Who>?>(null) }
    var asking by remember { mutableStateOf<Who?>(null) }
    var pin by remember { mutableStateOf("") }
    var note by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        Api.device = runCatching { Api.get("accounts") }.getOrDefault(JSONObject())
        val l = Api.device.list("accounts").map { Who(it.optLong("id"), it.s("name"), it.s("thumb"), it.optBoolean("on"), it.optBoolean("pin"), "", it.optBoolean("lock")) }.filter { !others || !it.on }.toMutableList()
        if (home && Api.me?.optBoolean("signedIn") == true) runCatching { Api.get("people") }.getOrNull()?.let { d ->
            val none = l.isEmpty() // a server from before accounts
            d.list("people").filter { x -> l.none { it.id == x.optLong("id") } }.forEach { l += Who(it.optLong("id"), it.s("title"), it.s("thumb"), none && it.optLong("id") == d.optLong("me"), it.optBoolean("protected"), it.s("uuid")) }
        }
        list = l
    }
    val go: (Who) -> Unit = { p ->
        if (p.on) { Api.opened = true; done(false) } else Api.scope.launch {
            try {
                // What the person leaving listened to and watched is theirs: sent before the other one takes over.
                if (!p.pin || pin.isNotEmpty()) { Sound.stop(); runCatching { Downloads.send() } }
                val r = if (p.uuid.isNotEmpty()) Api.post("people/switch", "uuid" to p.uuid, "pin" to pin) else Api.post("accounts/switch", "id" to p.id, "pin" to pin)
                if (r.optBoolean("pin")) { asking = p; note = "" } else { Sound.stop(); Downloads.leaving(); Api.opened = true; reload(); Api.changes++; done(true) }
            } catch (e: CancellationException) { throw e } catch (e: Exception) { note = e.message ?: "That didn’t work."; pin = "" }
        }
    }
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        val l = list
        val p = asking
        when {
            p != null -> {
                Text("PIN for " + Api.person(p.name))
                OutlinedTextField(pin, { pin = it.filter(Char::isDigit).take(4) }, label = { Text("PIN") }, singleLine = true, visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { OutlinedButton({ asking = null; pin = "" }, Modifier.focusRing()) { Text("Back") }; Button({ go(p) }, Modifier.focusRing()) { Text("Switch") } }
            }
            l == null -> CircularProgressIndicator()
            else -> Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                l.forEach { x ->
                    Row(Modifier.fillMaxWidth().focusRing().clip(MaterialTheme.shapes.medium).clickable(onClickLabel = if (x.on) "Stay as " + Api.person(x.name) else "Switch to " + Api.person(x.name)) { go(x) }.padding(6.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        Face(x.name, x.thumb, ring = x.on)
                        Column { Text(Api.person(x.name)); if (x.on) Dim("Signed in") else if (x.locked) Dim("Locked") else if (x.pin) Dim("PIN") }
                    }
                }
            }
        }
        if (note.isNotEmpty()) Text(note, color = MaterialTheme.colorScheme.error, textAlign = TextAlign.Center)
    }
}

/** When the app opens with more than one account on this device. */
@Composable
fun WhoPage() = Column(Modifier.fillMaxSize().safeDrawingPadding().verticalScroll(rememberScrollState()).padding(24.dp), Arrangement.spacedBy(18.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
    Text("Who’s watching?", style = MaterialTheme.typography.displaySmall, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
    Box(Modifier.widthIn(max = 420.dp)) { WhoList {} }
    OutlinedButton({ Api.adding = true }, Modifier.focusRing()) { Text("Add account") }
}

/** The account button's window: switch, add an account, stay signed in, sign out. */
@Composable
fun WhoIsWatching(close: () -> Unit) {
    val name = Api.me?.s("name")?.let(Api::person) ?: ""
    AlertDialog(close, { TextButton(close, Modifier.focusRing()) { Text("Close") } }, title = { Text("Accounts") }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            WhoList { close() }
            if (Api.device.list("accounts").any { it.optBoolean("on") }) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Column(Modifier.weight(1f)) { Text("Keep me signed in as me"); Dim("Frontarr opens straight as $name on this device, without asking who’s watching, until you sign out. Off, the sign-in ends after 90 days.") }
                Switch(Api.device.optBoolean("keep"), { on -> Api.run { Api.post("accounts/keep", "on" to on); Api.device = Api.get("accounts") } }, Modifier.focusRing().named("Keep me signed in as me"))
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton({ close(); Api.adding = true }, Modifier.focusRing()) { Text("Add account") }
                // Not with a server from before locks.
                if (Lock.info != null) OutlinedButton({ close(); Lock.settings = true }, Modifier.focusRing()) { Text("Lock…") }
                OutlinedButton({ close(); Api.signOut() }, Modifier.focusRing()) { Text("Sign out") }
            }
        }
    })
}
