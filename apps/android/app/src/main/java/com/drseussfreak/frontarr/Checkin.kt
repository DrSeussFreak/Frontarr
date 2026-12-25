package com.drseussfreak.frontarr

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.util.concurrent.TimeUnit

/**
 * Checks in with the server even when nobody opens Frontarr: it reports what
 * this phone has downloaded and deletes anything the owner removed. Android
 * runs it about every 15 minutes when there is a connection, keeps it after a
 * restart, and runs it once more soon after the phone starts. The person sees
 * "The owner removed …" the next time they open the app. The same run keeps
 * the phone's own copy up to date (Kept.background), so no second timer wakes
 * the phone.
 */
class Checkin(c: Context, p: WorkerParameters) : CoroutineWorker(c, p) {
    override suspend fun doWork(): Result {
        val c = applicationContext
        // On the main thread, like the app itself, so the list is never changed from two places at once.
        withContext(Dispatchers.Main) {
            if (!Downloads.opened) { Api.open(c); Downloads.open(c) }
            if (Api.server.isNotEmpty() && Api.cookie.isNotEmpty()) runCatching { Tracked.check() }
            // The phone's own copy (Kept.kt): what was changed here is sent, and what changed elsewhere is taken in, about once an hour.
            runCatching { Kept.open(c); Kept.background() }
        }
        return Result.success()
    }

    companion object {
        private const val EVERY = "checkin"
        private const val ONCE = "checkin-now"
        private val online = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()

        /** Every 15 minutes with a connection, from now on (kept if already set). */
        fun schedule(c: Context) = runCatching {
            WorkManager.getInstance(c).enqueueUniquePeriodicWork(EVERY, ExistingPeriodicWorkPolicy.KEEP,
                PeriodicWorkRequestBuilder<Checkin>(15, TimeUnit.MINUTES).setConstraints(online).build())
        }

        /** Once, as soon as there is a connection. */
        fun now(c: Context) = runCatching {
            WorkManager.getInstance(c).enqueueUniqueWork(ONCE, ExistingWorkPolicy.REPLACE,
                OneTimeWorkRequestBuilder<Checkin>().setConstraints(online).build())
        }
    }
}

/** The phone has started: check in once, and make sure the 15-minute check is set. */
class CheckinAtStart : BroadcastReceiver() {
    override fun onReceive(c: Context, i: Intent) {
        if (i.action != Intent.ACTION_BOOT_COMPLETED && i.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        Checkin.schedule(c)
        Checkin.now(c)
    }
}
