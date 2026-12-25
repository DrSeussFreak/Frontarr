package com.drseussfreak.frontarr

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import org.json.JSONObject

/** How a Refresh Frontarr stands, in lines: the same words as the web and the Mac. [now] is in seconds. */
object FreshText {
    private fun plural(n: Int, one: String) = "$n $one" + if (n == 1) "" else "s"
    fun ago(t: Long, now: Long): String {
        val s = maxOf(0L, now - t)
        return when {
            s < 90 -> "just now"
            s < 3600 -> "${Math.round(s / 60.0)} minutes ago"
            s < 86400 * 2 -> plural(Math.round(s / 3600.0).toInt(), "hour") + " ago"
            else -> plural(Math.round(s / 86400.0).toInt(), "day") + " ago"
        }
    }
    fun lines(s: JSONObject, now: Long): List<String> {
        if (s.optBoolean("running")) return listOf(s.optString("step").ifEmpty { "Starting" } + (if (s.optInt("total") > 0) " (${s.optInt("done")} of ${s.optInt("total")})" else "") + "…")
        if (s.optLong("finished") == 0L) return listOf("Not refreshed from here yet.")
        val out = mutableListOf("Last refreshed ${ago(s.optLong("finished"), now)}.")
        val added = s.optInt("added"); val removed = s.optInt("removed")
        out += if (s.optString("error").isNotEmpty()) "Reading Plex stopped: " + s.optString("error")
        else plural(s.optInt("titles"), "title") + " in your copy. " + if (added > 0 || removed > 0) "$added new, $removed gone." else "Nothing was added or removed."
        s.optJSONObject("backtrackarr")?.let { bt ->
            out += when (bt.optString("state")) {
                "running" -> {
                    val jobs = bt.optJSONArray("jobs")
                    val named = (0 until (jobs?.length() ?: 0)).joinToString(", ") { i -> jobs!!.getJSONObject(i).let { (it.optString("name") + " " + it.optString("state")).trim() } }
                    (if (bt.optBoolean("already")) "BackTrackarr was already refreshing" else "BackTrackarr is reading") + (if (named.isEmpty()) "" else ": $named") + "…"
                }
                "done" -> "BackTrackarr is up to date."
                else -> bt.optString("message")
            }
        }
        return out
    }
    /** How long to wait before asking again, in milliseconds; 0 when there is nothing to wait for. */
    fun wait(s: JSONObject): Long = if (s.optBoolean("running")) 1000 else if (s.optJSONObject("backtrackarr")?.optString("state") == "running") 5000 else 0
}

/**
 * Refresh Frontarr: the server reads this person's copy from Plex again and, for the owner, asks
 * BackTrackarr to do the same. Plex is asked to scan nothing: that is "Scan Plex libraries".
 */
@Composable
fun RefreshFrontarr(close: () -> Unit) {
    var state by remember { mutableStateOf<JSONObject?>(null) }
    var tick by remember { mutableIntStateOf(0) }
    LaunchedEffect(tick) {
        Api.attempt { state = Api.get("fresh").optJSONObject("state") ?: JSONObject() }
        val w = state?.let { FreshText.wait(it) } ?: 0
        if (w > 0) { delay(w); tick++ }
    }
    val s = state
    AlertDialog(close,
        confirmButton = { Button({ Api.run { state = Api.post("fresh").optJSONObject("state"); tick++ } }, Modifier.focusRing(), enabled = s != null && !s.optBoolean("running")) { Text("Refresh now") } },
        dismissButton = { TextButton(close, Modifier.focusRing()) { Text("Close") } },
        title = { Text("Refresh Frontarr") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Reads Plex again, so every screen shows how things are now. Nothing is scanned: to have Plex look for new files, use “Scan Plex libraries”.", style = MaterialTheme.typography.bodySmall)
                if (s == null) CircularProgressIndicator()
                else Column(Modifier.semantics { liveRegion = LiveRegionMode.Polite }, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FreshText.lines(s, System.currentTimeMillis() / 1000).forEach { Text(it) }
                }
            }
        })
}
