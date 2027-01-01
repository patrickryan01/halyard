package ai.embernet.halyard

import android.app.AlarmManager
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock
import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale

/**
 * Event reminders on the phone. Each reminder that falls in the next 24 hours is handed to the system's exact alarm clock
 * (AlarmManager.setExactAndAllowWhileIdle, under the USE_EXACT_ALARM permission the calendar's reminders are declared for), so a reminder
 * arrives at its minute even while the phone is idle in Doze. An inexact alarm can run up to an hour late. The core answers which reminders
 * are due (GET /api/cal/reminders); this re-arms them whenever the app starts, a calendar is saved or synced, and every five minutes while the
 * connection service runs, and the boot receiver starts that service again after a restart, when the system has cleared every alarm.
 */
object ReminderAlarms {
    const val ACTION = "ai.embernet.halyard.REMINDER"
    private const val PREFS = "reminders"
    private const val KEY = "armed"

    fun armAsync() { CoroutineScope(Dispatchers.IO).launch { try { arm(App.instance) } catch (_: Exception) {} } }

    private val lock = kotlinx.coroutines.sync.Mutex()

    suspend fun arm(ctx: Context) = lock.withLock { armLocked(ctx) }

    private suspend fun armLocked(ctx: Context) {
        val am = ctx.getSystemService(AlarmManager::class.java) ?: return
        val now = ZonedDateTime.now()
        val due = Api.getArr("/api/cal/reminders", "from" to now.format(DateTimeFormatter.ISO_OFFSET_DATE_TIME), "to" to now.plusHours(24).format(DateTimeFormatter.ISO_OFFSET_DATE_TIME)).objects()
        val prefs = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val before = prefs.getStringSet(KEY, emptySet()).orEmpty()
        val keep = HashSet<String>()
        for (r in due.take(200)) {
            val at = runCatching { Instant.parse(r.str("at")).toEpochMilli() }.getOrElse { runCatching { ZonedDateTime.parse(r.str("at")).toInstant().toEpochMilli() }.getOrNull() } ?: continue
            val mins = r.optInt("mins")
            val id = (r.str("key") + "|" + mins + "|" + r.str("start")).hashCode()
            val i = Intent(ctx, ReminderReceiver::class.java).setAction(ACTION).putExtra("title", r.str("title")).putExtra("start", r.str("start")).putExtra("mins", mins)
            val pi = PendingIntent.getBroadcast(ctx, id, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            try { am.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, pi) } catch (_: SecurityException) { am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, pi) }
            keep.add(id.toString())
        }
        // a reminder that is gone (removed, moved, changed) is cancelled
        for (old in before - keep) {
            val pi = PendingIntent.getBroadcast(ctx, old.toInt(), Intent(ctx, ReminderReceiver::class.java).setAction(ACTION), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_NO_CREATE)
            if (pi != null) { am.cancel(pi); pi.cancel() }
        }
        prefs.edit().putStringSet(KEY, keep).apply()
    }
}

/** Rings one reminder. It needs nothing from the core, so it works when the app has been closed. */
class ReminderReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, i: Intent) {
        if (i.action != ReminderAlarms.ACTION) return
        val title = i.getStringExtra("title").orEmpty()
        val start = runCatching { ZonedDateTime.parse(i.getStringExtra("start")).withZoneSameInstant(CalZone.id) }.getOrNull()
        val body = if (i.getIntExtra("mins", 0) == 0) t("Starting now")
        else t("Starts at {x}").replace("{x}", start?.format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(Locale.getDefault())) ?: "")
        val open = PendingIntent.getActivity(ctx, ("o" + title + start?.toEpochSecond()).hashCode(), Intent(ctx, MainActivity::class.java).putExtra("open", "calendar").putExtra("eventTitle", title).putExtra("eventStart", i.getStringExtra("start")).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = NotificationCompat.Builder(ctx, NotifySound.channel(ctx, "reminders")).setSmallIcon(android.R.drawable.ic_popup_reminder).setContentTitle(title.ifEmpty { "Halyard" }).setContentText(body)
            .setCategory(NotificationCompat.CATEGORY_REMINDER).setPriority(NotificationCompat.PRIORITY_HIGH).setAutoCancel(true).setContentIntent(open).build()
        ctx.getSystemService(NotificationManager::class.java).notify(("r" + title + start?.toEpochSecond()).hashCode(), n)
    }
}
