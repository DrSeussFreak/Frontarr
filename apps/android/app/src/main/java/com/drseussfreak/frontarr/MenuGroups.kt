package com.drseussfreak.frontarr

/**
 * The menu's groups, in one place: which entry sits in which group, the order a group shows them in, and
 * what a saved order, a hidden entry or a folded group does to that. Nothing here touches the screen or the
 * server (MenuGroupsTest tries it). The web and the Mac hold the same table (web/menu.js, MenuGroups.swift):
 * change all three together.
 */
object MenuGroups {
    val GROUPS = listOf("movies" to "Movies", "tv" to "TV", "live" to "Live TV", "books" to "Books", "music" to "Music", "photos" to "Photos", "other" to "Other libraries", "lists" to "Playlists", "discover" to "Discover", "yours" to "Yours", "manage" to "Manage")
    /** Every entry any Frontarr app has, in the order its group shows it. The libraries themselves come first in
     *  Library, pinned lists last in Lists. BackTrackarr's three pages have one id on the web and another in the apps. */
    val IN = linkedMapOf(
        "live" to listOf("live", "dvr"),
        "lists" to listOf("watchlist", "fixed", "smart", "collection"),
        "discover" to listOf("foryou", "explore", "requests", "add"),
        "yours" to listOf("notices", "bthistory", "bt/history", "btcalendar", "bt/calendar", "year", "btyear", "bt/year", "reports", "downloads", "together", "remote"),
        "manage" to listOf("activity", "arr", "apps", "checkup", "libraries", "copy", "hooks"))
    /** Only the owner ever sees these, whatever a saved order says. */
    val OWNER = IN.getValue("manage").toSet() + "add"
    /** Folded until somebody opens it. */
    val START_SHUT = listOf("manage")
    private val named = IN.flatMap { (g, l) -> l.map { it to g } }.toMap()
    private val rankOf = IN.values.flatMap { l -> l.mapIndexed { i, id -> id to 10 + i } }.toMap()

    /** An entry as the menu's rules see it: pin is a list somebody pinned, kind a group or divider made by hand. */
    data class Entry(val id: String, val pin: Boolean = false, val kind: String = "", val media: String = "")
    /** A library goes by its kind (media): films, shows, music, audiobooks, photos. Audiobookshelf's are books. */
    private val MEDIA = mapOf("movie" to "movies", "show" to "tv", "artist" to "music", "audiobook" to "books", "photo" to "photos")
    /** single: one entry only, shown as that entry with no heading over it, and never folded. */
    data class Group(val id: String, val title: String, val items: List<String>, val shut: Boolean, val single: Boolean = items.size == 1)
    /** all: every entry this person may have, hidden ones too, in menu order, each with its group. */
    data class Layout(val all: List<Pair<String, String>>, val top: List<String>, val groups: List<Group>, val bottom: List<String>, val hidden: List<String>)

    /** "top", a group's id, "bottom", or "" for the groups and dividers people once made themselves, which are gone. */
    fun groupOf(e: Entry): String = when {
        e.kind.isNotEmpty() || e.id.startsWith("g:") || e.id.startsWith("d:") -> ""
        e.id == "home" || e.id == "search" -> "top"
        e.id == "settings" -> "bottom"
        e.id in named -> named.getValue(e.id)
        e.pin -> "lists"
        e.id.startsWith("abs") -> "books"
        e.id.startsWith("lib") -> MEDIA[e.media] ?: "other"
        else -> "yours"
    }
    private fun rank(id: String) = rankOf[id] ?: when { id == "home" -> 0; id == "search" -> 1; id.startsWith("lib") -> 2; id.startsWith("abs") -> 3; else -> 99 }
    private fun where(g: String) = when (g) { "top" -> -1; "bottom" -> 99; else -> GROUPS.indexOfFirst { it.first == g } }

    /** Sorts the entries into the menu. order and hidden are what the person saved; shut is the groups the person folded. */
    fun layout(entries: List<Entry>, order: List<String>, hidden: List<String>, owner: Boolean, shut: List<String> = listOf()): Layout {
        fun at(id: String) = order.indexOf(id).let { if (it < 0) 1_000_000 else it }
        val seen = HashSet<String>()
        val all = entries.mapIndexedNotNull { n, e -> val g = groupOf(e); if (g.isEmpty() || (!owner && e.id in OWNER) || !seen.add(e.id)) null else Triple(e.id, g, n) }
            .sortedWith(compareBy({ where(it.second) }, { at(it.first) }, { rank(it.first) }, { it.third }))
        fun off(t: Triple<String, String, Int>) = t.second != "bottom" && t.first in hidden
        fun of(g: String) = all.filter { it.second == g && !off(it) }.map { it.first }
        return Layout(all.map { it.first to it.second }, of("top"), GROUPS.map { (id, title) -> of(id).let { Group(id, title, it, it.size > 1 && id in shut) } }.filter { it.items.isNotEmpty() }, of("bottom"), all.filter(::off).map { it.first })
    }

    /** The order to save after an entry is put before or after another one of its own group; null when they aren't in the same group. */
    fun moved(entries: List<Entry>, order: List<String>, owner: Boolean, id: String, target: String, after: Boolean): List<String>? {
        val all = layout(entries, order, listOf(), owner).all
        val a = all.firstOrNull { it.first == id } ?: return null; val t = all.firstOrNull { it.first == target } ?: return null
        if (id == target || a.second != t.second) return null
        val ids = all.map { it.first }.filter { it != id }.toMutableList()
        ids.add(ids.indexOf(target) + if (after) 1 else 0, id)
        return ids
    }

    /** Which groups are folded is one of the person's settings, the same in every app (null: never changed). The server keeps the newest. */
    fun shutOf(saved: List<String>?): List<String> = saved ?: START_SHUT
    /** Before that, each device kept its own note. What to send up once, or null: nothing kept, a broken note, or the server has folds already. */
    fun carry(kept: String?, serverHas: Boolean): List<String>? = if (serverHas) null else kept?.let { k -> runCatching { org.json.JSONArray(k).let { a -> (0 until a.length()).map { a.getString(it) } } }.getOrNull() }
    fun folded(now: List<String>, group: String): List<String> = if (group in now) now - group else now + group
}
