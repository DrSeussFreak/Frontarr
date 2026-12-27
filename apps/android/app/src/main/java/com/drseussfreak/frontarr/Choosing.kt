package com.drseussfreak.frontarr

// Titles ticked in a whole list, to add to a list or edit together. Only the rules are here, with no
// screen and no server; ChoosingTest tries them. The screens are Select.kt; the Mac's is Choosing.swift
// and the website's `chooser` in web/app.js.

/** A title that is ticked: all that is needed to add it to a list or edit it. */
data class Chosen(val key: String, val type: String)

/** What is ticked, in the order it was ticked. Never changed itself: each step gives a new one. */
class Choosing private constructor(private val by: Map<String, Chosen>) {
    constructor() : this(mapOf())
    val all get() = by.values.toList()
    val count get() = by.size
    fun has(key: String) = key in by
    fun tap(c: Chosen) = set(listOf(c), !has(c.key))
    fun set(cs: List<Chosen>, on: Boolean) = Choosing(if (on) LinkedHashMap(by).apply { cs.forEach { putIfAbsent(it.key, it) } } else by - cs.map { it.key }.toSet())

    sealed interface Editable {
        /** Those on the owner's own server, and how many others are left out. */
        data class Yes(val titles: List<Chosen>, val left: Int) : Editable
        /** None of them, or not all of one kind. */
        data object Mixed : Editable
        data object TooMany : Editable
    }
    /** Titles on somebody else's server have a key that isn't a number. */
    val editable: Editable get() {
        val own = all.filter { c -> c.key.isNotEmpty() && c.key.all { it in '0'..'9' } }
        return if (own.distinctBy { it.type }.size != 1) Editable.Mixed else if (own.size > TOGETHER) Editable.TooMany else Editable.Yes(own, count - own.size)
    }

    companion object {
        /** As many as go into one request. */
        const val MOST = 5000
        /** As many as are edited together. */
        const val TOGETHER = 500
        /** As many as the server puts into a list at a time. More go in turns. */
        const val AT_ONCE = 500
    }
}

/** "Drama, Crime" as two names; nothing between two commas is no name. */
fun namesIn(text: String): List<String> = text.split(',').map { it.trim() }.filter { it.isNotEmpty() }

/** Only what was filled in, as it is sent to the server; null when nothing was. */
fun togetherEdit(keys: List<String>, values: Map<String, String>, add: Map<String, String>, remove: Map<String, String>): Map<String, Any>? {
    val v = values.mapValues { it.value.trim() }.filterValues { it.isNotEmpty() }
    val a = add.mapValues { namesIn(it.value) }.filterValues { it.isNotEmpty() }; val r = remove.mapValues { namesIn(it.value) }.filterValues { it.isNotEmpty() }
    return if (v.isEmpty() && a.isEmpty() && r.isEmpty()) null else mapOf("keys" to keys, "values" to v, "add" to a, "remove" to r)
}

/** What happened to titles added to a list. The server skips and counts those already in it; with no server ([added] is null) that is only known later. */
fun addedSaid(added: Int?, already: Int, of: Int, to: String): String = when {
    added == null -> "Added to $to."
    of == 1 -> if (added > 0) "Added to $to." else "It’s already in $to."
    added == 0 -> "All $already were already in $to."
    already == 0 -> "Added $added to $to."
    already == 1 -> "Added $added to $to, 1 was already there."
    else -> "Added $added to $to, $already were already there."
}
