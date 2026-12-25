package com.drseussfreak.frontarr

import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.*
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

/** One place in a long list: a letter, year, rating or month, how many titles it has, and how many come before it. */
data class Mark(val label: String, val count: Int, val at: Int)
fun JSONObject.marks() = list("marks").map { Mark(it.s("label"), it.optInt("count"), it.optInt("at")) }

/**
 * The strip beside a long list: tap or drag to jump, or walk along it with a
 * remote and press OK. Marks with nothing are dim and the current one stands
 * out. [big] gets the label under the finger while dragging, then null.
 */
@Composable
fun MarkStrip(marks: List<Mark>, current: Int, big: (String?) -> Unit, jump: (Mark) -> Unit) {
    var over by remember(marks) { mutableIntStateOf(-1) }
    val now = marks.indexOfLast { it.count > 0 && it.at <= current }; val here = if (over >= 0) over else now
    val go by rememberUpdatedState(jump); val tell by rememberUpdatedState(big)
    BoxWithConstraints(Modifier.fillMaxHeight().width(if (marks.any { it.label.length > 2 }) 62.dp else 30.dp).padding(vertical = 6.dp)) {
        val row = minOf(26.dp, maxHeight / marks.size); val every = maxOf(1, kotlin.math.ceil(14.0 / row.value).toInt())
        Column(Modifier.fillMaxWidth().pointerInput(marks) {
            val h = row.toPx()
            awaitEachGesture {
                val d = awaitFirstDown(); d.consume()
                fun at(y: Float) { val i = (y / h).toInt().coerceIn(0, marks.lastIndex); if (i != over) { over = i; tell(marks[i].label) } }
                at(d.position.y)
                var lifted = false
                while (true) {
                    val c = awaitPointerEvent().changes.firstOrNull { it.id == d.id } ?: break
                    if (!c.pressed) { lifted = true; c.consume(); break }
                    at(c.position.y); c.consume()
                }
                val i = over; over = -1; tell(null)
                if (lifted && i in marks.indices) go(marks[i])
            }
        }) {
            marks.forEachIndexed { i, m ->
                val on = i == here
                // With more marks than fit, only every second or third is written; all can be reached.
                val write = on || i % every == 0 && kotlin.math.abs(i - here) >= every
                Box(Modifier.fillMaxWidth().height(row).focusRing()
                    .onKeyEvent { e -> if (e.key == Key.DirectionCenter || e.key == Key.Enter || e.key == Key.NumPadEnter) { if (e.type == KeyEventType.KeyUp) go(m); true } else false }
                    .focusable().semantics { contentDescription = m.label + ", " + if (m.count == 0) "nothing" else count(m.count, "title"); selected = i == now; onClick("Jump there") { go(m); true } }, Alignment.Center) {
                    if (write) Text(m.label, Modifier.clearAndSetSemantics {}.then(if (on) Modifier.clip(MaterialTheme.shapes.small).background(MaterialTheme.colorScheme.primary).padding(horizontal = 5.dp) else Modifier).alpha(if (m.count == 0) 0.35f else 1f),
                        color = if (on) MaterialTheme.colorScheme.onPrimary else Color.Unspecified, fontSize = 11.sp, lineHeight = 13.sp, fontWeight = if (on) FontWeight.Bold else FontWeight.Medium, maxLines = 1, softWrap = false)
                }
            }
        }
    }
}

/** The large letter in the middle of the list while the strip is dragged. */
@Composable
fun BoxScope.BigMark(label: String?) {
    if (label != null) Box(Modifier.align(Alignment.Center).defaultMinSize(130.dp, 130.dp).clip(MaterialTheme.shapes.extraLarge).background(MaterialTheme.colorScheme.primary).clearAndSetSemantics {}, Alignment.Center) {
        Text(label, Modifier.padding(horizontal = 22.dp), color = MaterialTheme.colorScheme.onPrimary, fontSize = if (label.length > 2) 34.sp else 72.sp, fontWeight = FontWeight.ExtraBold)
    }
}
