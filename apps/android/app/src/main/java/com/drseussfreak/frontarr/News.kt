package com.drseussfreak.frontarr

import android.app.Activity
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import kotlinx.coroutines.*

// News from the server as notifications: a new episode of a show you watch, a
// film from your watchlist that has arrived, and for the owner, recordings
// that finished or failed. Android looks about every 15 minutes, when there is
// a connection.

class News : JobService() {
    private var job: Job? = null
    override fun onStartJob(p: JobParameters): Boolean {
        job = CoroutineScope(Dispatchers.IO).launch { runCatching { look(this@News) }; runCatching { Widget.refresh(this@News) }; runCatching { TvRows.sync(this@News) }; jobFinished(p, false) }
        return true
    }
    override fun onStopJob(p: JobParameters): Boolean { job?.cancel(); return true }

    companion object {
        private const val ID = 41
        fun schedule(a: Activity) {
            if (Api.cookie.isEmpty()) return
            if (Build.VERSION.SDK_INT >= 33 && a.checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED && !Api.prefs.getBoolean("askedNews", false)) {
                Api.prefs.edit().putBoolean("askedNews", true).apply()
                a.requestPermissions(arrayOf(android.Manifest.permission.POST_NOTIFICATIONS), 4)
            }
            val js = a.getSystemService(JobScheduler::class.java)
            if (js.getPendingJob(ID) != null) return
            js.schedule(JobInfo.Builder(ID, ComponentName(a, News::class.java)).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPeriodic(15 * 60 * 1000L).setPersisted(true).build())
        }

        fun look(c: Context) {
            if (Api.cookie.isEmpty()) Api.open(c)
            if (Api.cookie.isEmpty()) return
            val k = "newsLast"
            val since = Api.prefs.getLong(k, 0)
            val f = runBlocking { Api.get("notifications", "since" to "$since") }
            if (!f.has("last")) return
            val items = f.list("items")
            val nm = c.getSystemService(NotificationManager::class.java)
            nm.createNotificationChannel(NotificationChannel("news", "New episodes and recordings", NotificationManager.IMPORTANCE_DEFAULT))
            val open = PendingIntent.getActivity(c, 0, Intent(c, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
            for (i in items.takeLast(5)) {
                nm.notify("news", i.optInt("id"), android.app.Notification.Builder(c, "news").setSmallIcon(android.R.drawable.stat_notify_more).setContentTitle(i.s("title")).setContentText(i.s("text")).setContentIntent(open).setAutoCancel(true).build())
            }
            if (items.size > 5) nm.notify("news", 0, android.app.Notification.Builder(c, "news").setSmallIcon(android.R.drawable.stat_notify_more).setContentTitle("Frontarr").setContentText("And ${items.size - 5} more new things.").setContentIntent(open).setAutoCancel(true).build())
            Api.prefs.edit().putLong(k, f.optLong("last")).apply()
            runCatching { Center.look(c) }
        }
    }
}
