package ai.embernet.halyard

import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime

/**
 * The zone every calendar time is read and shown in: the person's own zone from Hearth when Hearth is connected and keeps one, and the
 * phone's own zone otherwise. The core passes the phone's zone to Hearth once (when the person has none there) and answers with the zone to
 * use; it is kept so a reminder that rings while the app is closed tells its time in the same zone.
 */
object CalZone {
    private const val KEY = "calZone"
    @Volatile private var zone: ZoneId? = null
    @Volatile var reported = false

    val id: ZoneId
        get() = zone ?: (runCatching { ZoneId.of(App.instance.getSharedPreferences("ui", 0).getString(KEY, "") ?: "") }.getOrNull() ?: ZoneId.systemDefault()).also { zone = it }

    fun now(): ZonedDateTime = ZonedDateTime.now(id)
    fun today(): LocalDate = LocalDate.now(id)

    /** Takes the zone the core names; an empty or unknown name goes back to the phone's own. Says whether the zone changed. */
    fun set(name: String?): Boolean {
        val next = runCatching { ZoneId.of(name ?: "") }.getOrNull() ?: ZoneId.systemDefault()
        val changed = next != id
        zone = next
        App.instance.getSharedPreferences("ui", 0).edit().putString(KEY, if (name.isNullOrEmpty()) "" else next.id).apply()
        return changed
    }

    /** A zone with an explicit name only counts when it is a real one, never plain UTC, which Hearth ignores too. */
    fun deviceName(): String = ZoneId.systemDefault().id
}
