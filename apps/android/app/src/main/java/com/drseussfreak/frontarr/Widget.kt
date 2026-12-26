package com.drseussfreak.frontarr

import org.json.JSONObject
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.widget.RemoteViews
import kotlinx.coroutines.*

// A home-screen widget: what you were watching, and the next recording. It is
// refreshed with the news, about every 15 minutes.

class Widget : AppWidgetProvider() {
    override fun onUpdate(c: Context, m: AppWidgetManager, ids: IntArray) {
        val done = goAsync()
        CoroutineScope(Dispatchers.IO).launch { runCatching { refresh(c) }; done.finish() }
    }

    companion object {
        fun refresh(c: Context) {
            val m = AppWidgetManager.getInstance(c)
            val ids = m.getAppWidgetIds(ComponentName(c, Widget::class.java))
            if (ids.isEmpty()) return
            if (Api.cookie.isEmpty()) Api.open(c)
            if (Api.cookie.isEmpty()) { // signed out: nothing of the last person's stays on the home screen
                val v = RemoteViews(c.packageName, R.layout.widget)
                v.setTextViewText(R.id.watching, "Nobody is signed in."); v.setTextViewText(R.id.recording, "")
                v.setOnClickPendingIntent(R.id.widget, PendingIntent.getActivity(c, 0, Intent(c, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE))
                m.updateAppWidget(ids, v); return
            }
            val home = runCatching { Api.ask("GET", "home", quiet = true) as JSONObject }.getOrElse { if ((it as? Failure)?.locked == true) null else return }
            val row = home?.list("rows")?.firstOrNull { it.s("title").startsWith("Continue") } ?: home?.list("rows")?.firstOrNull()
            val watching = row?.list("cards").orEmpty().take(3).joinToString("\n") { x -> if (x.s("type") == "episode") x.s("show") + " · S" + x.optInt("season") + " E" + x.optInt("episode") else x.s("title") }
            val rec = if (home == null) null else runCatching { Api.ask("GET", "recordings", quiet = true) as JSONObject }.getOrNull()?.list("scheduled").orEmpty().filter { it.optLong("ends") * 1000 > System.currentTimeMillis() }.minByOrNull { it.optLong("begins") }
            val v = RemoteViews(c.packageName, R.layout.widget)
            v.setTextViewText(R.id.watching, if (home == null) "Frontarr is locked." else watching.ifEmpty { "Nothing in progress." })
            v.setTextViewText(R.id.recording, rec?.let { it.s("show").ifEmpty { it.s("title") } + " · " + time(it.optLong("begins")) + (if (it.s("channel").isNotEmpty()) " · " + it.s("channel") else "") } ?: if (home == null) "" else "Nothing planned.")
            v.setOnClickPendingIntent(R.id.widget, PendingIntent.getActivity(c, 0, Intent(c, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE))
            m.updateAppWidget(ids, v)
        }
    }
}
