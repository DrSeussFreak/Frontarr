package com.drseussfreak.frontarr

import android.content.Context
import android.net.Uri
import android.os.SystemClock
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.HttpDataSource
import androidx.media3.exoplayer.upstream.DefaultLoadErrorHandlingPolicy
import androidx.media3.exoplayer.upstream.LoadErrorHandlingPolicy
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.io.IOException
import java.io.InterruptedIOException
import java.net.SocketTimeoutException

/**
 * Playing goes on when Frontarr's address changes: leaving home, coming back,
 * or the server starting again. Both addresses lead to the same server, so
 * each time the player opens something it is asked for at the address in use
 * now, and a read that broke off is tried again there. What the player already
 * holds plays meanwhile.
 */
@OptIn(UnstableApi::class)
object PlayOn {
    /** The connection broke and nothing has come through since. */
    @Volatile var lost = false; private set

    private class Moved : IOException("Frontarr is reached another way now")
    private fun both() = listOf(Api.home, Api.away).filter { it.isNotEmpty() }
    /** The same thing at the address in use now. Only between this server's own two. */
    fun here(u: Uri): Uri {
        val s = u.toString(); val both = both()
        val at = both.firstOrNull { s.startsWith("$it/") } ?: return u
        return if (Api.server == at || Api.server !in both) u else Uri.parse(Api.server + s.removePrefix(at))
    }
    /** The way there failed, rather than Frontarr or Plex saying no. */
    fun cutOff(e: Throwable): Boolean {
        val all = generateSequence(e) { it.cause }.take(6).toList()
        all.firstNotNullOfOrNull { it as? HttpDataSource.InvalidResponseCodeException }?.let { return Api.between(it.responseCode) }
        // Stopping or seeking also breaks off a read.
        if (all.any { it is InterruptedIOException && it !is SocketTimeoutException }) return false
        return all.any { it is HttpDataSource.HttpDataSourceException || it is Failure && it.offline }
    }

    fun sources(c: Context) = DataSource.Factory { Source(com.drseussfreak.frontarr.sources(c).createDataSource()) }
    private class Source(private val to: DataSource) : DataSource by to {
        private fun <T> kept(f: () -> T): T = try { f().also { lost = false } } catch (e: IOException) { if (cutOff(e)) { lost = true; Api.lost() }; throw e }
        private var way = "" // the address this was opened at
        override fun open(d: DataSpec): Long { val u = here(d.uri); way = Api.server; return kept { to.open(d.buildUpon().setUri(u).build()) } }
        override fun read(b: ByteArray, at: Int, n: Int): Int {
            // One film can be one long read, which would otherwise stay on the old way to the end.
            if (way != Api.server && way in both() && Api.server in both()) throw Moved()
            used = SystemClock.elapsedRealtime()
            return kept { to.read(b, at, n) }
        }
        override fun getResponseHeaders() = to.responseHeaders
    }

    /** Waits about two minutes for a lost connection; any other trouble is told as soon as before. */
    val patience = object : DefaultLoadErrorHandlingPolicy() {
        override fun getMinimumLoadableRetryCount(type: Int) = 45
        override fun getRetryDelayMsFor(e: LoadErrorHandlingPolicy.LoadErrorInfo): Long = when {
            e.exception is Moved -> 0
            cutOff(e.exception) -> if (e.errorCount > 40) C.TIME_UNSET else minOf(e.errorCount * 500L, 3000L)
            e.errorCount > 3 -> C.TIME_UNSET
            else -> super.getRetryDelayMsFor(e)
        }
    }

    /** When a stream was last read. */
    @Volatile private var used = 0L
    private var watching = false
    /** Away may only have been for a moment, while the server at home started again: looked at again each minute while something plays. */
    fun watch() {
        if (watching) return
        watching = true
        Api.scope.launch { while (true) { delay(60000); if (Api.server == Api.away && used > 0 && SystemClock.elapsedRealtime() - used < 60000 && Api.choose()) Api.changes++ } }
    }
}
