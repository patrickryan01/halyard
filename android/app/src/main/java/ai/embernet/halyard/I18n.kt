package ai.embernet.halyard

import android.content.Context
import org.json.JSONObject
import java.util.Locale

/** The phone speaks with the desktop's own word lists: English text in, the person's language out. */
object I18n {
    private var map: Map<String, String> = emptyMap()

    fun load(ctx: Context) {
        val l = Locale.getDefault()
        val code = when (l.language) {
            "zh" -> "zh-Hans"
            "no", "nn", "nb" -> "nb"
            else -> l.language
        }
        map = try {
            val j = JSONObject(ctx.assets.open("i18n/$code.json").bufferedReader().use { it.readText() })
            j.keys().asSequence().associateWith { j.getString(it) }
        } catch (_: Exception) { emptyMap() }
        // the words only the phone app uses
        try {
            val all = JSONObject(ctx.assets.open("i18n-mobile.json").bufferedReader().use { it.readText() })
            all.optJSONObject(code)?.let { j -> map = map + j.keys().asSequence().associateWith { j.getString(it) } }
        } catch (_: Exception) {}
    }

    fun t(s: String): String = map[s]?.takeIf { it.isNotEmpty() } ?: s
}

fun t(s: String) = I18n.t(s)
