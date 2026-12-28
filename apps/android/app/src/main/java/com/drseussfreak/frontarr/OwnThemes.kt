package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow

/**
 * Themes somebody made. They're kept with the settings ("themes"), as the web
 * page writes them, so what this app doesn't use (CSS, corners) stays as it is.
 */
object OwnThemes {
    /** The one being changed, shown before it's saved. */
    var draft by mutableStateOf<JSONObject?>(null)
    val colors = listOf("bg" to "Background", "side" to "Sidebar", "panel" to "Cards", "text" to "Text", "dim" to "Dim text", "button" to "Buttons (web)", "accent" to "Highlight", "line" to "Borders")
    val fonts = listOf("" to "The usual", "serif" to "Serif", "mono" to "Fixed width")
    fun raw(): List<JSONObject> = Api.settings.list("themes").filter { it.s("id").startsWith("own-") && read(it) != null }
    fun hex(s: String): Long? = if (s.length == 7 && s[0] == '#') s.drop(1).toLongOrNull(16)?.or(0xff000000) else null
    fun text(v: Long) = "#%06x".format(v and 0xffffff)
    fun read(o: JSONObject): Theme? {
        fun c(k: String) = hex(o.s(k))
        return Theme(o.s("name").ifEmpty { "My theme" }, o.s("group"), c("bg") ?: return null, c("panel") ?: return null, c("line") ?: return null, c("text") ?: return null, c("dim") ?: return null, c("accent") ?: return null, c("side") ?: c("panel")!!, o.s("font"))
    }
    fun all(): Map<String, Theme> = raw().associate { it.s("id") to read(it)!! }
    fun find(id: String): Theme? = if (id.startsWith("own-")) raw().firstOrNull { it.s("id") == id }?.let(::read) else themes[id]
    /** With "Follow this device", the light theme takes over while the device is light. */
    fun usingLight(dark: Boolean) = !dark && Api.settings.optBoolean("followDevice")
    fun use(id: String, dark: Boolean) { if (usingLight(dark)) Api.keep("themeLight", id) else { Api.keep("theme", id); Api.keep("accent", "") } }
    private fun light(c: Long): Double { fun f(n: Long): Double { val x = (n and 255) / 255.0; return if (x <= 0.03928) x / 12.92 else ((x + 0.055) / 1.055).pow(2.4) }; return 0.2126 * f(c shr 16) + 0.7152 * f(c shr 8) + 0.0722 * f(c) }
    private fun contrast(a: Long, b: Long): Double { val x = light(a); val y = light(b); return (max(x, y) + 0.05) / (min(x, y) + 0.05) }
    fun group(bg: Long) = if (light(bg) > 0.18) "Light" else "Dark"
    /** What is hard to read, in words. */
    fun problems(o: JSONObject): List<String> = listOf(Triple("text", 4.5, listOf("bg", "panel", "side")), Triple("dim", 3.0, listOf("bg", "panel", "side")), Triple("accent", 3.0, listOf("bg", "panel"))).mapNotNull { (k, least, on) ->
        val c = hex(o.s(k)) ?: return@mapNotNull null
        val bad = on.filter { b -> hex(o.s(b))?.let { contrast(c, it) < least } ?: false }.map { colors.toMap().getValue(it).lowercase() }
        if (bad.isEmpty()) null else "${colors.toMap().getValue(k)} is hard to read on ${bad.joinToString(" and ")}."
    }
    @Composable
    fun letters(font: String): Typography {
        val f = when (font) { "serif" -> FontFamily.Serif; "mono" -> FontFamily.Monospace; else -> return MaterialTheme.typography }
        val t = MaterialTheme.typography
        return remember(font, t) {
            fun TextStyle.f() = copy(fontFamily = f)
            Typography(t.displayLarge.f(), t.displayMedium.f(), t.displaySmall.f(), t.headlineLarge.f(), t.headlineMedium.f(), t.headlineSmall.f(), t.titleLarge.f(), t.titleMedium.f(), t.titleSmall.f(), t.bodyLarge.f(), t.bodyMedium.f(), t.bodySmall.f(), t.labelLarge.f(), t.labelMedium.f(), t.labelSmall.f())
        }
    }
}

fun themeInUse(dark: Boolean): Theme = OwnThemes.draft?.let(OwnThemes::read)
    ?: (if (OwnThemes.usingLight(dark)) OwnThemes.find(Api.settings.s("themeLight")) ?: themes["paper"] else OwnThemes.find(Api.settings.s("theme"))) ?: plum

/** Under the theme list: change or make an own theme, and follow this device. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun OwnThemeRows() {
    val dark = isSystemInDarkTheme(); val st = Api.settings
    var editing by remember { mutableStateOf<Pair<JSONObject, Boolean>?>(null) } // the theme, and whether it's new
    val light = OwnThemes.usingLight(dark)
    val id = if (light) st.s("themeLight").ifEmpty { "paper" } else st.s("theme").ifEmpty { "plum" }
    val now = themeInUse(dark); val mine = OwnThemes.raw().firstOrNull { it.s("id") == id }
    FlowRow(Modifier.padding(vertical = 6.dp), Arrangement.spacedBy(8.dp), Arrangement.spacedBy(4.dp)) {
        if (mine != null) Button({ editing = mine.copy() to false }, Modifier.focusRing()) { Text("Change “${now.name}”") }
        OutlinedButton({
            val t = mine?.copy() ?: JSONObject().put("group", now.group).put("bg", OwnThemes.text(now.bg)).put("panel", OwnThemes.text(now.panel)).put("line", OwnThemes.text(now.line)).put("text", OwnThemes.text(now.text)).put("dim", OwnThemes.text(now.dim))
                .put("accent", OwnThemes.hex(st.s("accent"))?.takeIf { !light }?.let(OwnThemes::text) ?: OwnThemes.text(now.accent))
            if (OwnThemes.hex(t.s("side")) == null) t.put("side", OwnThemes.text(now.side))
            if (OwnThemes.hex(t.s("button")) == null) t.put("button", OwnThemes.text(now.panel))
            t.put("id", "own-" + java.util.UUID.randomUUID().toString().replace("-", "").take(12)).put("name", (now.name + if (mine == null) ", my way" else " copy").take(40))
            editing = t to true
        }, Modifier.focusRing(), enabled = OwnThemes.raw().size < 30) { Text("Make my own from “${now.name}”") }
    }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { Text("Follow this device’s light or dark", Modifier.weight(1f)); Switch(st.optBoolean("followDevice"), { Api.keep("followDevice", it) }, Modifier.focusRing().named("Follow this device’s light or dark")) }
    if (st.optBoolean("followDevice")) Choice("While it’s light", (OwnThemes.all() + themes).filter { it.value.light }.map { it.key to it.value.name }, st.s("themeLight").ifEmpty { "paper" }, show = true) { Api.keep("themeLight", it) }
    editing?.let { (t, fresh) -> OwnThemeEditor(t, fresh, dark) { editing = null } }
}

/** Every colour of one theme. The app behind it changes at once. */
@Composable
private fun OwnThemeEditor(from: JSONObject, fresh: Boolean, dark: Boolean, close: () -> Unit) {
    var t by remember { mutableStateOf(from) }; var open by remember { mutableStateOf("") }; var sure by remember { mutableStateOf(false) }
    DisposableEffect(Unit) { OwnThemes.draft = from; onDispose { OwnThemes.draft = null } }
    fun set(k: String, v: String) { t = t.copy().put(k, v).also { n -> OwnThemes.hex(n.s("bg"))?.let { n.put("group", OwnThemes.group(it)) } }; OwnThemes.draft = t }
    Dialog(close) {
        Surface(shape = MaterialTheme.shapes.large, tonalElevation = 0.dp, modifier = Modifier.border(1.dp, MaterialTheme.colorScheme.outlineVariant, MaterialTheme.shapes.large)) {
            Column(Modifier.padding(20.dp)) {
                Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()), Arrangement.spacedBy(6.dp)) {
                    OutlinedTextField(t.s("name"), { set("name", it.take(40)) }, Modifier.fillMaxWidth(), label = { Text("Name") }, singleLine = true)
                    OwnThemes.colors.forEach { (k, label) ->
                        val c = OwnThemes.hex(t.s(k)) ?: 0xff000000
                        TextButton({ open = if (open == k) "" else k }, Modifier.fillMaxWidth().focusRing()) {
                            Box(Modifier.size(24.dp).background(Color(c), CircleShape).border(1.dp, MaterialTheme.colorScheme.outline, CircleShape)); Spacer(Modifier.width(12.dp))
                            Text(label, Modifier.weight(1f), MaterialTheme.colorScheme.onSurface); Dim(t.s(k))
                        }
                        if (open == k) listOf("Red" to 16, "Green" to 8, "Blue" to 0).forEach { (name, shift) ->
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(name, Modifier.width(56.dp))
                                Slider(((c shr shift) and 255).toFloat(), { v -> set(k, OwnThemes.text((c and (255L shl shift).inv()) or (v.toLong().coerceIn(0, 255) shl shift))) }, Modifier.weight(1f).semantics { contentDescription = "$label, $name" }, valueRange = 0f..255f)
                            }
                        }
                    }
                    Choice("Letters", OwnThemes.fonts, t.s("font").takeIf { it != "rounded" } ?: "", show = true) { set("font", it) }
                    OwnThemes.problems(t).forEach { Text("⚠ $it", color = MaterialTheme.colorScheme.error) }
                    Dim("Corners, space between posters and CSS are changed on the web page, under Customize.")
                }
                Row(Modifier.fillMaxWidth().padding(top = 12.dp), Arrangement.spacedBy(8.dp, Alignment.End)) {
                    if (!fresh) TextButton({
                        if (!sure) { sure = true; return@TextButton }
                        val id = t.s("id")
                        Api.keep("themes", JSONArray(Api.settings.list("themes").filter { it.s("id") != id }))
                        if (Api.settings.s("theme") == id) Api.keep("theme", "plum")
                        if (Api.settings.s("themeLight") == id) Api.keep("themeLight", "")
                        close()
                    }, Modifier.focusRing()) { Text(if (sure) "Really delete?" else "Delete") }
                    TextButton(close, Modifier.focusRing()) { Text("Cancel") }
                    Button({
                        val l = Api.settings.list("themes").toMutableList(); val i = l.indexOfFirst { it.s("id") == t.s("id") }
                        if (i < 0) l.add(t) else l[i] = t
                        Api.keep("themes", JSONArray(l))
                        if (!OwnThemes.usingLight(dark) || t.s("group") == "Light") OwnThemes.use(t.s("id"), dark)
                        close()
                    }, Modifier.focusRing(), enabled = t.s("name").isNotBlank()) { Text("Save") }
                }
            }
        }
    }
}
