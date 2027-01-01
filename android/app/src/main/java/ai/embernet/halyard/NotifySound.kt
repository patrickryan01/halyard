package ai.embernet.halyard

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context

/**
 * The "play a sound with notifications" setting, the same one the desktop keeps (notifySound, on until the person turns it off). Android
 * fixes a channel's sound when the channel is made, so each kind of notification has a loud channel and a quiet one with the same name, and
 * only the one the setting picks exists at a time. The setting is remembered here too because a reminder rings while the app is closed.
 */
object NotifySound {
    private const val KEY = "notifySound"
    private val kinds = listOf(Triple("mail", "New mail", NotificationManager.IMPORTANCE_DEFAULT), Triple("chat", "Chat", NotificationManager.IMPORTANCE_HIGH),
        Triple("reminders", "Calendar reminders", NotificationManager.IMPORTANCE_HIGH))

    /** The channel a notification of this kind goes to. */
    fun channelId(base: String, sound: Boolean) = if (sound) base else base + "_quiet"

    fun on(ctx: Context) = ctx.getSharedPreferences("ui", 0).getString(KEY, "true") != "false"

    /** Takes the value from the core's settings; says whether it changed. */
    fun remember(ctx: Context, value: String?): Boolean {
        if (value.isNullOrEmpty()) return false
        val was = on(ctx)
        ctx.getSharedPreferences("ui", 0).edit().putString(KEY, value).apply()
        return was != (value != "false")
    }

    fun channel(ctx: Context, base: String) = channelId(base, on(ctx))

    /** Makes the channel the setting picks for each kind and removes the other one. */
    fun apply(ctx: Context) {
        val nm = ctx.getSystemService(NotificationManager::class.java)
        val sound = on(ctx)
        for ((base, name, importance) in kinds) {
            val ch = NotificationChannel(channelId(base, sound), t(name), importance)
            if (!sound) ch.setSound(null, null)
            nm.createNotificationChannel(ch)
            nm.deleteNotificationChannel(channelId(base, !sound))
        }
    }
}

/** What a message is sent as: plain text only when the person chose that, and text with its HTML part otherwise, as the desktop does. */
fun bodyHtmlFor(format: String?, text: String): String = if (format == "plain") "" else plainToHtml(text)

fun plainToHtml(text: String): String {
    fun esc(s: String) = s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
    return "<div>" + text.replace("\r\n", "\n").split("\n").joinToString("") { if (it.isEmpty()) "<div><br></div>" else "<div>" + esc(it) + "</div>" } + "</div>"
}
