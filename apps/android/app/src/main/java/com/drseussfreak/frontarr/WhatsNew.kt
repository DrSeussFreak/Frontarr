package com.drseussfreak.frontarr

import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

/**
 * The "What's new" card: shown once after an update, never on a fresh install,
 * and again whenever asked for in Settings.
 *
 * For every release: set [VERSION] to versionName in app/build.gradle.kts (a
 * unit test checks that they match, so no release ships with an old card) and
 * rewrite [ITEMS] in plain words, most useful first. New sentences also go in
 * web/lang, like every other sentence on screen.
 */
object WhatsNew {
    const val VERSION = "0.2.65"
    val ITEMS = listOf(
        "Less on each page. Play stays in front with the two or three things you use most beside it; the rest is under More, in the same order on the web, the Mac and Android.",
        "On a film or show: Play, Download, Mark as watched and Add to a list stay out; Start over, Share, Play on another device and the rest are under More.",
        "On a playlist: Play all, Shuffle and Edit stay out; Start over, Show on Home, Pin to menu, Rename and Delete are under More.",
        "In a library: the second sort and Manage library are under More.",
        "A few names are now the same in every app, such as “Instant mix”, “Clear filters” and “Save as a smart playlist”.",
    )

    enum class After { SHOW, QUIET, FRESH }
    /** What to do when the app opens. [seen] is the release whose card was closed here, [fresh] a first install. */
    fun after(seen: String?, fresh: Boolean, version: String = VERSION): After = when {
        seen == version -> After.QUIET
        seen == null && fresh -> After.FRESH
        else -> After.SHOW
    }

    /** The card is wanted: after an update, or asked for in Settings. */
    var open by mutableStateOf(false)
    private var app: Context? = null
    private fun prefs(c: Context) = c.getSharedPreferences("whats_new", Context.MODE_PRIVATE)
    private fun mark(c: Context) = prefs(c).edit().putString("seen", VERSION).apply()

    fun attach(c: Context) {
        app = c.applicationContext
        val info = runCatching { c.packageManager.getPackageInfo(c.packageName, 0) }.getOrNull()
        when (after(prefs(c).getString("seen", null), info == null || info.firstInstallTime == info.lastUpdateTime)) {
            After.SHOW -> open = true
            After.FRESH -> mark(c) // a new install has nothing to be told
            After.QUIET -> {}
        }
    }
    /** Closed: remembered on this device. */
    fun close() { open = false; app?.let(::mark) }
}

@Composable
fun WhatsNewCard() {
    AlertDialog(
        onDismissRequest = { WhatsNew.close() },
        confirmButton = { TextButton({ WhatsNew.close() }, Modifier.focusRing()) { Text("OK") } },
        title = { Text("What’s new in ${WhatsNew.VERSION}", Modifier.semantics { heading() }) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), Arrangement.spacedBy(10.dp)) {
                WhatsNew.ITEMS.forEach { item ->
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Box(Modifier.padding(top = 7.dp).size(7.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primary))
                        Text(item)
                    }
                }
            }
        },
    )
}
