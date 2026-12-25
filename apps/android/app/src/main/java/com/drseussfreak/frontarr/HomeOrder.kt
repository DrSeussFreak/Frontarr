package com.drseussfreak.frontarr

/**
 * The order of Home's rows, in one place: what a saved order does to the rows the server sends, and what is
 * saved when a row is moved. Nothing here touches the screen or the server (HomeOrderTest tries it). A row is
 * known by its title. The Mac holds the same (HomeOrder.swift): change both together.
 *
 * The server sends the rows as it builds them. A person's order ("home.order" in their settings) names the rows
 * they arranged; a row it doesn't name, such as one that is new, comes after those, in the server's order. A row
 * the order names that isn't sent just now (nothing in it today) keeps its place for when it's back.
 */
object HomeOrder {
    /** The saved order with every row the server sends added, each once. */
    private fun whole(titles: List<String>, order: List<String>) = (order + titles).distinct()
    /** Every row the server sends, in the person's order. This is what Settings lists. */
    fun arranged(titles: List<String>, order: List<String>): List<String> { val here = titles.toSet(); return whole(titles, order).filter { it in here } }
    /** The rows Home shows: the same, without the hidden ones. */
    fun shown(titles: List<String>, order: List<String>, hidden: List<String>) = arranged(titles, order).filter { it !in hidden }
    /**
     * The order to save after a row goes one place up (-1) or down (1) among the rows on screen; null at the edge.
     * On Home itself the hidden rows aren't on screen, so they are stepped over ([past]).
     */
    fun moved(titles: List<String>, order: List<String>, title: String, by: Int, past: List<String> = listOf()): List<String>? {
        val all = arranged(titles, order).toMutableList(); val seen = all.filter { it !in past }
        val i = seen.indexOf(title); if (i < 0 || by == 0 || i + by !in seen.indices) return null
        val beside = seen[i + by]
        all.remove(title); val at = all.indexOf(beside); if (at < 0) return null
        all.add(if (by < 0) at else at + 1, title)
        // Rows that aren't sent just now stay where they were.
        val here = titles.toSet(); val next = all.iterator()
        return whole(titles, order).map { if (it in here) next.next() else it }
    }
}
