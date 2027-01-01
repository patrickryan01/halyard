package ai.embernet.halyard

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.*

/**
 * Keeps the mail core running while the app is closed, so the sync loops keep going and new mail raises a notification. The house pattern
 * (Rung, HotLoop): a quiet ongoing notice, restarted at boot and after an update.
 */
class SyncService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var seq = 0
    private var job: Job? = null

    override fun onBind(i: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val n: Notification = NotificationCompat.Builder(this, "sync").setSmallIcon(android.R.drawable.stat_notify_sync).setContentTitle("Halyard")
            .setContentText(t("Mail is connected")).setOngoing(true).setContentIntent(open).setPriority(NotificationCompat.PRIORITY_MIN).build()
        if (android.os.Build.VERSION.SDK_INT >= 34) startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE) else startForeground(1, n)
    }

    override fun onStartCommand(i: Intent?, flags: Int, startId: Int): Int {
        if (job?.isActive != true) job = scope.launch {
            try { Core.start(App.instance) } catch (_: Exception) { return@launch }
            // the calendar's reminders go to the system's exact alarm clock, now and every five minutes, so a restart or a sync never loses one
            launch { while (isActive) { try { ReminderAlarms.arm(this@SyncService) } catch (_: Exception) {}; delay(5 * 60_000L) } }
            while (isActive) {
                try {
                    val cfg = Api.getObj("/api/state").getJSONObject("settings")
                    if (NotifySound.remember(this@SyncService, cfg.optString("notifySound"))) NotifySound.apply(this@SyncService)
                    val on = cfg.optString("notifications") != "false"
                    val r = Api.getObj("/api/events", "since" to seq, timeoutMs = 40_000)
                    val first = seq == 0
                    seq = r.optInt("seq", seq)
                    if (on && !first) for (e in r.optJSONArray("events")?.objects() ?: emptyList()) when (e.str("type")) {
                        "new" -> notifyMail(e.str("from"), e.str("subject"), e.str("id"))
                        "chat" -> notifyChat(e.str("from"), e.str("subject"), e.str("id"))
                    }
                } catch (_: Exception) { delay(3000) }
            }
        }
        return START_STICKY
    }

    private fun notifyMail(from: String, subject: String, id: String) {
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = NotificationCompat.Builder(this, NotifySound.channel(this, "mail")).setSmallIcon(android.R.drawable.ic_dialog_email).setContentTitle(from.ifEmpty { "Halyard" })
            .setContentText(subject).setAutoCancel(true).setContentIntent(open).build()
        getSystemService(NotificationManager::class.java).notify(("m" + id).hashCode(), n)
    }

    /** One notification per conversation: a newer message in it replaces the one before, as Hearth's own push does. */
    private fun notifyChat(title: String, body: String, channel: String) {
        val open = PendingIntent.getActivity(this, 1, Intent(this, MainActivity::class.java).putExtra("open", "chat").addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = NotificationCompat.Builder(this, NotifySound.channel(this, "chat")).setSmallIcon(android.R.drawable.stat_notify_chat).setContentTitle(title.ifEmpty { "Halyard" })
            .setContentText(body).setAutoCancel(true).setContentIntent(open).setPriority(NotificationCompat.PRIORITY_HIGH).build()
        getSystemService(NotificationManager::class.java).notify(("c" + channel).hashCode(), n)
    }

    override fun onDestroy() { scope.cancel(); super.onDestroy() }

    companion object {
        fun start(ctx: Context) { try { ContextCompat.startForegroundService(ctx, Intent(ctx, SyncService::class.java)) } catch (_: Exception) {} }
    }
}

class BootReceiver : android.content.BroadcastReceiver() {
    override fun onReceive(ctx: Context, i: Intent) { SyncService.start(ctx) }
}
