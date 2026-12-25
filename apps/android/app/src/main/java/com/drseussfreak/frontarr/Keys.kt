package com.drseussfreak.frontarr

import android.content.Context
import android.view.KeyEvent
import android.view.inputmethod.InputMethodManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.media3.ui.PlayerView
import kotlinx.coroutines.launch
import org.json.JSONObject

// Keyboards, TV remotes and game controllers. A controller's buttons become
// the remote's keys (Android itself turns the stick into arrows), and a keyboard gets
// the same shortcuts as the Mac app and the website. The keys can be changed
// on the website (Customize, Keyboard shortcuts) and follow you here.

/** What a key asks for. */
enum class Do { Search, Help, Back, Home, Live, Recordings, Watchlist, Notices, Settings, Go, PlayPause, Play, Pause, Rewind, Forward, Mute, Next, Previous }

object Keys {
    /** The video that is open, and its view, while one plays. */
    var video: Video? = null
    var view: PlayerView? = null
    var help by mutableStateOf(false)
    /** Where a key wants the app to go; the page watches this. */
    var go by mutableStateOf<String?>(null)

    /** The keys that can be changed, by name, with what they are out of the box.
     *  The website and the Mac app use the same names and the same letters. */
    val standard = linkedMapOf("search" to "/", "help" to "?", "play" to "k", "back" to "j", "forward" to "l", "mute" to "m", "next" to "n", "previous" to "p")
    val names = mapOf("search" to "Search", "help" to "Show this list", "play" to "Play or pause", "back" to "Back 10 seconds", "forward" to "Forward 30 seconds", "mute" to "Sound off and on", "next" to "Next episode", "previous" to "Start again, or the one before")
    /** After G: where to go. */
    val places = linkedMapOf('h' to (Do.Home to "Home"), 'l' to (Do.Live to "Live TV"), 'd' to (Do.Recordings to "Recordings"), 'w' to (Do.Watchlist to "Watchlist"), 'n' to (Do.Notices to "Notices"), 's' to (Do.Settings to "Settings"))
    private val pages = mapOf(Do.Home to "home", Do.Live to "live", Do.Recordings to "dvr", Do.Watchlist to "watchlist", Do.Notices to "notices", Do.Settings to "settings")

    /** The person's own keys over the standard ones. A key used twice goes to the first. */
    fun table(own: JSONObject?): Map<String, String> = standard.mapValues { (k, v) -> own?.optString(k, "")?.trim()?.lowercase()?.takeIf { it.length == 1 && it != " " && it != "g" } ?: v }

    /** Controller buttons as the remote's keys: A is OK, B is Back, X plays and
     *  pauses, Y opens the menu of what is in focus, the shoulders skip back and
     *  forward, the triggers go to the one before and the next. */
    fun asRemote(code: Int): Int = when (code) {
        KeyEvent.KEYCODE_BUTTON_A -> KeyEvent.KEYCODE_DPAD_CENTER
        KeyEvent.KEYCODE_BUTTON_B, KeyEvent.KEYCODE_ESCAPE -> KeyEvent.KEYCODE_BACK
        KeyEvent.KEYCODE_BUTTON_X, KeyEvent.KEYCODE_BUTTON_START -> KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE
        KeyEvent.KEYCODE_BUTTON_Y -> KeyEvent.KEYCODE_MENU
        KeyEvent.KEYCODE_BUTTON_L1 -> KeyEvent.KEYCODE_MEDIA_REWIND
        KeyEvent.KEYCODE_BUTTON_R1 -> KeyEvent.KEYCODE_MEDIA_FAST_FORWARD
        KeyEvent.KEYCODE_BUTTON_L2 -> KeyEvent.KEYCODE_MEDIA_PREVIOUS
        KeyEvent.KEYCODE_BUTTON_R2 -> KeyEvent.KEYCODE_MEDIA_NEXT
        KeyEvent.KEYCODE_BUTTON_SELECT -> KeyEvent.KEYCODE_SEARCH
        else -> code
    }

    /**
     * What a key press means, or null when it is left to whatever is in focus.
     * [code] is the key after [asRemote]; [ch] the character it types, lower case, or 0.
     * [typing]: a text box has the keyboard. [playing]: a video is open.
     * [bars]: the video's buttons are showing. [afterG]: G was pressed just before.
     */
    fun decide(code: Int, ch: Char, ctrl: Boolean, alt: Boolean, typing: Boolean, playing: Boolean, bars: Boolean, afterG: Boolean, keys: Map<String, String> = standard): Do? {
        when (code) {
            KeyEvent.KEYCODE_SEARCH -> return Do.Search
            KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE, KeyEvent.KEYCODE_HEADSETHOOK -> return Do.PlayPause
            KeyEvent.KEYCODE_MEDIA_PLAY -> return Do.Play
            KeyEvent.KEYCODE_MEDIA_PAUSE, KeyEvent.KEYCODE_MEDIA_STOP -> return Do.Pause
            KeyEvent.KEYCODE_MEDIA_REWIND, KeyEvent.KEYCODE_MEDIA_SKIP_BACKWARD, KeyEvent.KEYCODE_MEDIA_STEP_BACKWARD -> return Do.Rewind
            KeyEvent.KEYCODE_MEDIA_FAST_FORWARD, KeyEvent.KEYCODE_MEDIA_SKIP_FORWARD, KeyEvent.KEYCODE_MEDIA_STEP_FORWARD -> return Do.Forward
            KeyEvent.KEYCODE_MEDIA_NEXT -> return Do.Next
            KeyEvent.KEYCODE_MEDIA_PREVIOUS -> return Do.Previous
        }
        if (ctrl && (code == KeyEvent.KEYCODE_F || code == KeyEvent.KEYCODE_K)) return Do.Search
        if (alt && code == KeyEvent.KEYCODE_DPAD_LEFT) return Do.Back
        if (typing || ctrl || alt) return null
        if (playing) {
            // With the buttons hidden, left and right move through the film; with them showing, they move between the buttons.
            if (!bars && code == KeyEvent.KEYCODE_DPAD_LEFT) return Do.Rewind
            if (!bars && code == KeyEvent.KEYCODE_DPAD_RIGHT) return Do.Forward
            if (code == KeyEvent.KEYCODE_SPACE && !bars) return Do.PlayPause
        }
        if (ch == 0.toChar()) return null
        if (afterG && !playing) return places[ch]?.first
        val name = keys.entries.firstOrNull { it.value == ch.toString() }?.key
        return when (name) {
            "search" -> if (playing) null else Do.Search
            "help" -> Do.Help
            "play" -> if (playing) Do.PlayPause else null
            "back" -> if (playing) Do.Rewind else null
            "forward" -> if (playing) Do.Forward else null
            "mute" -> if (playing) Do.Mute else null
            "next" -> if (playing) Do.Next else null
            "previous" -> if (playing) Do.Previous else null
            else -> if (ch == 'g' && !playing) Do.Go else null
        }
    }

    private var gAt = 0L
    /** When an arrow was last pressed: a page that is still loading then leaves the remote where it is. */
    var movedAt = 0L

    /** Looks at a key before the page does. Returns the key to pass on, or null when it has been dealt with. */
    fun before(a: MainActivity, e: KeyEvent): KeyEvent? {
        val code = asRemote(e.keyCode)
        val k = if (code == e.keyCode) e else KeyEvent(e.downTime, e.eventTime, e.action, code, e.repeatCount, e.metaState, e.deviceId, e.scanCode, e.flags, e.source)
        if (e.action == KeyEvent.ACTION_DOWN && code in KeyEvent.KEYCODE_DPAD_UP..KeyEvent.KEYCODE_DPAD_RIGHT) movedAt = e.eventTime
        val v = video
        val typing = (a.getSystemService(Context.INPUT_METHOD_SERVICE) as? InputMethodManager)?.isAcceptingText == true
        val ch = k.unicodeChar.let { if (it <= 0 || it > 0xffff) 0.toChar() else it.toChar().lowercaseChar() }
        val afterG = k.eventTime - gAt < 1500
        val what = decide(code, ch, k.isCtrlPressed, k.isAltPressed, typing, v != null, view?.isControllerFullyVisible != false, afterG, table(Api.settings.optJSONObject("keys"))) ?: return k
        // Signed out or locked: nothing but the page itself answers.
        if (Lock.shut || Api.me?.optBoolean("signedIn") != true) return if (what in listOf(Do.PlayPause, Do.Play, Do.Pause)) null else k
        if (k.action != KeyEvent.ACTION_DOWN) return null
        if (k.repeatCount > 0 && what != Do.Rewind && what != Do.Forward) return null
        gAt = if (what == Do.Go) k.eventTime else 0
        if (what == Do.Back) a.onBackPressedDispatcher.onBackPressed() else act(what, v)
        return null
    }

    fun act(what: Do, v: Video?) {
        val music = Sound.controller
        when (what) {
            Do.Search -> { v?.end(); go = "search" }
            Do.Help -> help = true
            Do.Back -> {}
            Do.Home, Do.Live, Do.Recordings, Do.Watchlist, Do.Notices, Do.Settings -> go = pages[what]
            Do.Go -> {}
            Do.PlayPause -> if (v != null) { if (v.player.isPlaying) v.player.pause() else v.player.play() } else music?.run { if (isPlaying) pause() else if (mediaItemCount > 0) play() }
            Do.Play -> if (v != null) v.player.play() else music?.run { if (mediaItemCount > 0) play() }
            Do.Pause -> if (v != null) v.player.pause() else music?.pause()
            Do.Rewind -> if (v != null) v.go(maxOf(0, v.now - 10000)) else music?.seekBack()
            Do.Forward -> if (v != null) v.go(v.now + 30000) else music?.seekForward()
            Do.Mute -> v?.player?.let { it.volume = if (it.volume > 0f) 0f else 1f }
            Do.Next -> if (v != null) v.next?.let { v.start(it) } else music?.seekToNextMediaItem()
            Do.Previous -> if (v != null) v.go(0) else music?.seekToPrevious()
        }
    }
}

/** The list of keys, for ? and for Settings. */
@Composable
fun KeysHelp(close: () -> Unit) {
    val k = Keys.table(Api.settings.optJSONObject("keys"))
    val list = rememberScrollState(); val scope = rememberCoroutineScope()
    // Nothing in the list can be chosen, so the arrows scroll it.
    val arrows = Modifier.onKeyEvent { e -> val up = e.key == Key.DirectionUp; if (!up && e.key != Key.DirectionDown) false else { if (e.type == KeyEventType.KeyDown) scope.launch { list.scrollBy(if (up) -240f else 240f) }; true } }
    @Composable fun line(key: String, what: String) = Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp)) { Text(key, Modifier.widthIn(min = 120.dp), fontWeight = FontWeight.Bold); Text(what) }
    AlertDialog(close, { TextButton(close, arrows.focusRing()) { Text("Close") } }, title = { Text("Keys, remote and controller") }, text = {
        Column(Modifier.verticalScroll(list), Arrangement.spacedBy(6.dp)) {
            Head("Keyboard")
            line(k["search"]!! + "  or Ctrl F", "Search"); line("G then H", "Home")
            Keys.places.entries.drop(1).forEach { (c, p) -> line("G then ${c.uppercaseChar()}", p.second) }
            line("Esc  or Alt ←", "Back"); line("Arrows, Enter", "Move and choose"); line(k["help"]!!, "This list")
            Head("While a video plays")
            line("Space  or " + k["play"]!!.uppercase(), "Play or pause"); line("←  or " + k["back"]!!.uppercase(), "Back 10 seconds"); line("→  or " + k["forward"]!!.uppercase(), "Forward 30 seconds")
            line(k["mute"]!!.uppercase(), "Sound off and on"); line(k["next"]!!.uppercase(), "Next episode"); line(k["previous"]!!.uppercase(), "Start again"); line("Esc", "Close")
            Head("TV remote")
            line("Arrows, OK", "Move and choose"); line("Hold OK", "More actions for a title"); line("Back", "Go back; hide the video’s buttons"); line("← →", "Skip while the video’s buttons are hidden"); line("Play/Pause, ⏪ ⏩", "Work everywhere")
            Head("Game controller")
            line("Stick or D-pad", "Move"); line("A", "Choose"); line("B", "Back"); line("X or Start", "Play or pause"); line("Y", "More actions for a title")
            line("L1, R1", "Back 10 seconds, forward 30"); line("L2, R2", "Start again, next episode"); line("Select", "Search")
            Dim("The letter keys can be changed on the website: Customize, Keyboard shortcuts. They follow you to every device.")
        }
    })
}
