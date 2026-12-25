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
    const val VERSION = "0.2.62"
    val ITEMS = listOf(
        "Fold a group of the menu in one Frontarr app and it is folded in all of them: on your Mac, on the web and on this phone. Each person has their own.",
        "With no connection the change is remembered and sent later. What this phone had folded before was carried over.",
        "Home has a new row, New TV: the shows that just got an episode, one card for each show, saying which episode is the newest. Move it or hide it with Change, like any row.",
        "The connected apps’ status page now says “left” after a download’s time, as the queue does. In Queue and calendar, a date from another year shows its year.",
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
