package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

// Which way in: Frontarr is reached at its home address or at its away
// address, and both lead to the same server. A small sign says which one is in
// use, or that no server answers. While the app is on screen it looks every
// half minute, every ten seconds while nothing answers, and at once when the
// app comes back to the front: back to home when home answers again, over to
// away when home stops. What plays goes on (PlayOn).

enum class Way(val word: String, val tip: String) {
    HOME("At home", "Frontarr is reached at its home address."),
    AWAY("Away", "Frontarr is reached at its away address. It goes back to home by itself."),
    NONE("No server", "Frontarr doesn’t answer right now. It is tried again by itself.");
    companion object {
        /** The way in use. With one address only, that one's kind. */
        fun of(server: String, home: String, away: String, noServer: Boolean): Way = when {
            noServer || server.isEmpty() -> NONE
            server == home -> HOME
            server == away -> AWAY
            server.startsWith("https://") -> AWAY
            else -> HOME
        }
        /** How long until the next look: sooner while nothing answers. */
        fun wait(noServer: Boolean): Long = if (noServer) 10_000 else 30_000
        /** Whether it is time to look: [next] is when the look after the last one is due. Also when the clock went back. */
        fun due(now: Long, next: Long, noServer: Boolean): Boolean = now >= next || next - now > wait(noServer)
        private var watching = false
        @Volatile private var next = 0L
        /** The next look comes in [ms] at the latest: back at the front, or the phone's copy has just taken over. */
        fun sooner(ms: Long) { next = minOf(next, android.os.SystemClock.elapsedRealtime() + ms) }
        fun watch() {
            if (watching) return
            watching = true
            // Looked at every two seconds, so a server that has just stopped answering is tried again in ten seconds, not at the end of a half minute begun before.
            Api.scope.launch { while (true) { delay(2000); val now = android.os.SystemClock.elapsedRealtime()
                if (Live.front && Api.me?.optBoolean("signedIn") == true && due(now, next, Api.noServer)) { Api.lookAtWay(); next = android.os.SystemClock.elapsedRealtime() + wait(Api.noServer) } } }
        }
    }
}

/** The sign itself: a dot and a word, small and out of the way. */
@Composable
fun WaySign(modifier: Modifier = Modifier, way: Way = Way.of(Api.server, Api.home, Api.away, Api.noServer)) {
    // With no server and a copy on the phone, the sign says what is being shown.
    val copy = way == Way.NONE && Api.onCopy
    val word = if (copy) "Offline" else way.word
    val said = Tr.of(word) + ". " + Tr.of(if (copy) "Frontarr doesn’t answer right now, so this is what the phone kept. It catches up by itself." else way.tip)
    Row(modifier.clearAndSetSemantics { contentDescription = said }, Arrangement.spacedBy(6.dp), Alignment.CenterVertically) {
        Box(Modifier.size(8.dp).clip(CircleShape).background(when (way) { Way.HOME -> Color(0xFF4CAF50); Way.AWAY -> Color(0xFFFF9800); Way.NONE -> Color(0xFFE53935) }))
        Text(word, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
    }
}
