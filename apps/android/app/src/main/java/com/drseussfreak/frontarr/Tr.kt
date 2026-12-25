package com.drseussfreak.frontarr

import android.content.Context
import androidx.compose.material3.LocalTextStyle
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.TextUnit
import org.json.JSONObject
import java.util.Locale

/** Translations. The screens are written in English; what is shown goes
 *  through here on its way to the screen. One dictionary per language, the
 *  same files the website uses (web/lang, copied into the app when it is
 *  built): English sentence to translated sentence. Text with no translation
 *  stays in English. "auto" follows the phone's language. */
object Tr {
    val langs = listOf("en" to "English", "es" to "Español")
    var choice by mutableStateOf("auto"); private set
    /** Counts up when the language changes, so what is on screen is drawn again. */
    var turn by mutableIntStateOf(0); private set
    var lang = "en"; private set
    private var opened = false
    private var app: Context? = null
    private var exact = mapOf<String, String>()
    private var pats = listOf<Pair<Regex, String>>()
    private var frag = mapOf<String, String>()
    private var byFirst = mapOf<Char, List<String>>()
    private val cache = HashMap<String, String>()

    fun open(c: Context) {
        if (opened) return
        opened = true; app = c.applicationContext
        choice = c.getSharedPreferences("lang", Context.MODE_PRIVATE).getString("lang", "auto") ?: "auto"
        load()
    }
    fun choose(v: String) {
        val c = app ?: return
        choice = v; c.getSharedPreferences("lang", Context.MODE_PRIVATE).edit().putString("lang", v).apply()
        load(); turn++
    }
    private fun load() {
        val want = if (choice == "auto") Locale.getDefault().language.lowercase() else choice
        lang = if (langs.any { it.first == want }) want else "en"
        val j = if (lang == "en") null else runCatching { JSONObject(app!!.assets.open("lang/$lang.json").bufferedReader().use { it.readText() }) }.getOrNull()
        use(j?.optJSONObject("strings").pairs(), j?.optJSONObject("pieces").pairs())
    }
    private fun JSONObject?.pairs(): Map<String, String> = if (this == null) mapOf() else keys().asSequence().associateWith { optString(it) }

    /** use takes a dictionary. A key with {} in it is a sentence with values in those places; pieces are parts of sentences a value is joined to. */
    @Synchronized fun use(strings: Map<String, String>, pieces: Map<String, String> = mapOf()) {
        val e = HashMap<String, String>(); val p = ArrayList<Pair<Regex, String>>(); val f = HashMap<String, String>()
        for ((k0, v0) in pieces) { val k = k0.trim(); val v = v0.trim(); if (k.isEmpty() || v.isEmpty()) continue; e[k] = v; if (k.any { !it.isLetter() }) f[k] = v }
        for ((k0, v0) in strings) {
            val k = k0.trim(); val v = v0.trim()
            if (k.isEmpty() || v.isEmpty()) continue
            if ("{}" in k) { p += Regex("^" + k.split("{}").joinToString("([\\s\\S]+?)") { Regex.escape(it) } + "$") to v; continue }
            e[k] = v
            // Also part of a longer sentence, only when it plainly is one: a film's name is never changed word by word.
            if ((k.length >= 10 && ' ' in k) || (k.length >= 4 && k.last() in ":.,")) f[k] = v
        }
        exact = e; frag = f; pats = p.sortedByDescending { it.first.pattern.length }
        byFirst = f.keys.groupBy { it[0] }.mapValues { l -> l.value.sortedByDescending { it.length } }
        cache.clear()
    }
    private fun letter(c: Char?) = c != null && c.isLetterOrDigit()
    private fun pieces(s: String): String? {
        val out = StringBuilder(); var i = 0; var hit = false
        while (i < s.length) {
            val list = if (i == 0 || !letter(s[i - 1]) || !letter(s[i])) byFirst[s[i]] else null
            val m = list?.firstOrNull { k -> s.startsWith(k, i) && !(letter(k.last()) && letter(s.getOrNull(i + k.length))) }
            if (m != null) { out.append(frag[m]); i += m.length; hit = true } else out.append(s[i++])
        }
        return if (hit) out.toString() else null
    }
    private val counted = Regex("^(\\d[\\d.,\\s]*) (.+)$")
    private fun one(s: String): String? {
        cache[s]?.let { return it.ifEmpty { null } }
        var t = exact[s]
        if (t == null) counted.find(s)?.let { n -> exact[n.groupValues[2]]?.let { t = n.groupValues[1] + " " + it } } // "12 results"
        if (t == null) for ((re, to) in pats) {
            val x = re.find(s) ?: continue
            var i = 1
            t = Regex("\\{\\}").replace(to) { _ -> val v = x.groupValues.getOrElse(i++) { "" }; pieces(v) ?: v }
            break
        }
        if (t == null) t = pieces(s)
        if (cache.size > 4000) cache.clear()
        cache[s] = t ?: ""
        return t
    }
    /** of translates one piece of text, keeping the spaces around it. */
    @Synchronized fun of(s: String): String {
        if (lang == "en" || exact.isEmpty() || s.none { it.isLetter() }) return s
        val core = s.trim()
        val t = one(core) ?: return s
        val at = s.indexOf(core)
        return s.substring(0, at) + t + s.substring(at + core.length)
    }
}

/** Every Text in the app comes through here: the same as Material's, with
 *  the words translated first. (It is found before Material's because it is
 *  in the app's own package.) */
@Composable
fun Text(
    text: String, modifier: Modifier = Modifier, color: Color = Color.Unspecified, fontSize: TextUnit = TextUnit.Unspecified, fontStyle: FontStyle? = null, fontWeight: FontWeight? = null,
    fontFamily: FontFamily? = null, letterSpacing: TextUnit = TextUnit.Unspecified, textDecoration: TextDecoration? = null, textAlign: TextAlign? = null, lineHeight: TextUnit = TextUnit.Unspecified,
    overflow: TextOverflow = TextOverflow.Clip, softWrap: Boolean = true, maxLines: Int = Int.MAX_VALUE, minLines: Int = 1, onTextLayout: ((TextLayoutResult) -> Unit)? = null, style: TextStyle = LocalTextStyle.current,
) {
    Tr.open(LocalContext.current)
    Tr.turn // read, so a change of language draws this again
    androidx.compose.material3.Text(text = Tr.of(text), modifier = modifier, color = color, fontSize = fontSize, fontStyle = fontStyle, fontWeight = fontWeight, fontFamily = fontFamily, letterSpacing = letterSpacing,
        textDecoration = textDecoration, textAlign = textAlign, lineHeight = lineHeight, overflow = overflow, softWrap = softWrap, maxLines = maxLines, minLines = minLines, onTextLayout = onTextLayout, style = style)
}

/** The name of a film, song or person: the same in every language, even when it is also a word ("Home", "Storage"). */
@Composable
fun Name(text: String, modifier: Modifier = Modifier, color: Color = Color.Unspecified, fontWeight: FontWeight? = null, textAlign: TextAlign? = null, maxLines: Int = Int.MAX_VALUE, style: TextStyle = LocalTextStyle.current) =
    androidx.compose.material3.Text(text, modifier, color, fontWeight = fontWeight, textAlign = textAlign, overflow = TextOverflow.Ellipsis, maxLines = maxLines, style = style)
