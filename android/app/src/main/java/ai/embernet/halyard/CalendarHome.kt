package ai.embernet.halyard

import android.app.DatePickerDialog
import android.app.TimePickerDialog
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.time.*
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale

/**
 * The calendar between Mail and Chat: the same local calendar the desktop has, kept by the same core. It lists what is coming, adds, edits and
 * removes events (a repeating one asks whether you mean this one, the ones after it or all of them), and every reminder is handed to the
 * system's exact alarm clock (ReminderAlarms). A calendar on a server keeps its own screen, one tap away.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CalendarHome(m: Model) {
    var server by remember { mutableStateOf(false) }
    if (server) { androidx.activity.compose.BackHandler { server = false }; CalendarScreen(m); return }
    val scope = rememberCoroutineScope()
    var events by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var calendars by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var hearth by remember { mutableStateOf(false) }
    var syncNote by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var editing by remember { mutableStateOf<JSONObject?>(null) }
    var asking by remember { mutableStateOf<JSONObject?>(null) }
    val ctx = LocalContext.current
    val prefs = remember { ctx.getSharedPreferences("ui", 0) }
    val wide = androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp >= 600
    var chosen by remember { mutableStateOf(runCatching { CalView.valueOf(prefs.getString("calView", "") ?: "") }.getOrNull()) }
    val view = chosen ?: if (wide) CalView.Month else CalView.Agenda
    var date by remember { mutableStateOf(CalZone.today()) }
    var picked by remember { mutableStateOf(CalZone.today()) }
    val fallback = MaterialTheme.colorScheme.primary
    val occ = remember(events, calendars, fallback) { buildOccs(events, calendars, fallback) }

    fun load() = scope.launch {
        try {
            // the phone says which zone it is in, once; the core passes it to Hearth when the person has none there and answers with the zone to show
            if (!CalZone.reported) { CalZone.reported = true; runCatching { Api.post("/api/cal/zone", JSONObject().put("device", CalZone.deviceName())) } }
            val st = Api.getObj("/api/cal/state")
            if (CalZone.set(st.optJSONObject("zone")?.optString("zone"))) { date = CalZone.today(); picked = date }
            calendars = st.optJSONArray("calendars")?.objects() ?: emptyList()
            hearth = st.optBoolean("hearth")
            syncNote = st.optJSONObject("sync")?.optString("error").orEmpty()
            val (a, b) = calRange(view, date)
            val zone = CalZone.id
            // a day either side, so an event that crosses midnight or sits in another zone is still found
            events = Api.getArr("/api/cal/events", "from" to a.minusDays(1).atStartOfDay(zone).format(DateTimeFormatter.ISO_OFFSET_DATE_TIME), "to" to b.plusDays(1).atStartOfDay(zone).format(DateTimeFormatter.ISO_OFFSET_DATE_TIME)).objects()
            error = ""
            ReminderAlarms.armAsync()
        } catch (e: Exception) { error = e.message ?: "error" }
    }
    LaunchedEffect(view, date) { load() }
    // a tapped reminder opens its own event: go to its day, then open it once the day's events are in
    LaunchedEffect(m.openEventStart, events) {
        val st = m.openEventStart ?: return@LaunchedEffect
        val z = runCatching { ZonedDateTime.parse(st) }.getOrNull() ?: run { m.openEventStart = null; return@LaunchedEffect }
        val d = z.withZoneSameInstant(CalZone.id).toLocalDate()
        if (date != d) { date = d; picked = d; return@LaunchedEffect }
        val hit = events.firstOrNull { it.str("title") == m.openEventTitle && runCatching { ZonedDateTime.parse(it.str("start")).toInstant() == z.toInstant() }.getOrDefault(false) }
        if (hit != null) { editing = hit; m.openEventStart = null; m.openEventTitle = null }
    }

    Scaffold(
        topBar = { TopAppBar(title = { Text(t("Calendar")) }, actions = { TextButton({ server = true }) { Text(t("Server calendars")) } }) },
        floatingActionButton = {
            FloatingActionButton({
                val start = CalZone.now().plusHours(1).withMinute(0).withSecond(0).withNano(0)
                editing = JSONObject().put("title", "").put("start", start.format(DateTimeFormatter.ISO_OFFSET_DATE_TIME)).put("end", start.plusHours(1).format(DateTimeFormatter.ISO_OFFSET_DATE_TIME))
                    .put("allDay", false).put("reminders", JSONArray().put(10)).put("isNew", true)
            }) { Icon(Icons.Filled.Add, t("New event")) }
        },
    ) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            if (error.isNotEmpty()) Text(error, Modifier.padding(16.dp), color = MaterialTheme.colorScheme.error)
            if (hearth && syncNote.isNotEmpty()) Text(t("Hearth calendar sync") + ": " + syncNote, Modifier.padding(horizontal = 16.dp, vertical = 4.dp), style = MaterialTheme.typography.bodySmall)
            CalHeader(view, date, { chosen = it; prefs.edit().putString("calView", it.name).apply() }, { date = calStep(view, date, it) }, { date = CalZone.today(); picked = date })
            Row(Modifier.weight(1f).fillMaxWidth()) {
                if (wide && view != CalView.Agenda) CalSide(date, picked, calendars, { picked = it; date = it }, { date = date.plusMonths(it.toLong()) })
                Box(Modifier.weight(1f).fillMaxHeight()) {
                    when (view) {
                        CalView.Agenda -> AgendaList(occ, date) { editing = it }
                        CalView.Day -> HourGrid(listOf(date), occ) { editing = it }
                        CalView.Week -> HourGrid(calRange(CalView.Week, date).first.let { f -> (0 until 7).map { f.plusDays(it.toLong()) } }, occ) { editing = it }
                        CalView.Month -> MonthView(date, occ, picked, wide, { picked = it; if (it.month != date.month) date = it }) { editing = it }
                    }
                }
            }
        }
    }

    editing?.let { e ->
        EventEditor(e, calendars, onDismiss = { editing = null },
            onSave = { body, repeating ->
                if (repeating && !e.optBoolean("isNew")) asking = body.put("__save", true) else scope.launch {
                    try { Api.post("/api/cal/event/save", body); editing = null; load() } catch (x: Exception) { m.say(x.message ?: "error") }
                }
            },
            onDelete = { asking = JSONObject().put("key", e.str("key")).put("repeats", e.optString("repeats").isNotEmpty()).put("__save", false) })
    }
    asking?.let { a ->
        val saving = a.optBoolean("__save")
        val repeats = a.optBoolean("repeats") || saving
        fun go(scopeName: String) = scope.launch {
            try {
                if (saving) { a.remove("__save"); a.put("scope", scopeName); Api.post("/api/cal/event/save", a) }
                else Api.post("/api/cal/event/remove", JSONObject().put("key", a.str("key")).put("scope", scopeName))
                asking = null; editing = null; load()
            } catch (x: Exception) { asking = null; m.say(x.message ?: "error") }
        }
        if (!repeats) { LaunchedEffect(a) { go("this") } } else
        AlertDialog({ asking = null }, title = { Text(if (saving) t("Change a repeating event") else t("Remove a repeating event")) },
            text = { Column { Text(t("Which ones do you mean?")) } },
            confirmButton = {
                Column(horizontalAlignment = androidx.compose.ui.Alignment.End) {
                    TextButton({ go("this") }) { Text(t("Only this one")) }
                    TextButton({ go("following") }) { Text(t("This and the ones after it")) }
                    TextButton({ go("all") }) { Text(t("All of them")) }
                }
            }, dismissButton = { TextButton({ asking = null }) { Text(t("Cancel")) } })
    }
}

private fun timeText(iso: String): String = runCatching {
    ZonedDateTime.parse(iso).withZoneSameInstant(CalZone.id).format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(Locale.getDefault()))
}.getOrDefault("")

private val leads = listOf(-1, 0, 5, 10, 15, 30, 60, 1440)
private fun leadLabel(n: Int) = when (n) { -1 -> t("No reminder"); 0 -> t("At the time"); 60 -> t("1 hour before"); 1440 -> t("1 day before"); else -> t("{n} minutes before").replace("{n}", n.toString()) }
private val repeatChoices = listOf("" to "Does not repeat", "DAILY" to "Every day", "WEEKLY" to "Every week", "MONTHLY" to "Every month", "YEARLY" to "Every year")

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun EventEditor(e: JSONObject, calendars: List<JSONObject>, onDismiss: () -> Unit, onSave: (JSONObject, Boolean) -> Unit, onDelete: () -> Unit) {
    val ctx = LocalContext.current
    val isNew = e.optBoolean("isNew")
    var title by remember { mutableStateOf(e.str("title")) }
    var place by remember { mutableStateOf(e.str("place")) }
    var notes by remember { mutableStateOf(e.str("notes")) }
    var allDay by remember { mutableStateOf(e.optBoolean("allDay")) }
    var start by remember { mutableStateOf(runCatching { ZonedDateTime.parse(e.str("start")).withZoneSameInstant(CalZone.id) }.getOrDefault(CalZone.now())) }
    var end by remember { mutableStateOf(runCatching { ZonedDateTime.parse(e.str("end")).withZoneSameInstant(CalZone.id) }.getOrDefault(CalZone.now().plusHours(1))) }
    val repeatsNow = e.optString("repeats").isNotEmpty()
    var freq by remember { mutableStateOf("") }
    val first = e.optJSONArray("reminders")?.let { if (it.length() > 0) it.getInt(0) else -1 } ?: -1
    var lead by remember { mutableStateOf(if (isNew && e.optJSONArray("reminders") == null) 10 else first) }
    var leadMenu by remember { mutableStateOf(false) }
    var repMenu by remember { mutableStateOf(false) }
    val choices = calendars.filter { !it.optBoolean("hidden") && it.str("source") != "holiday" }
    val editableCal = choices.firstOrNull()
    var calId by remember { mutableStateOf(e.optString("calendar").ifEmpty { editableCal?.str("id") ?: "" }) }
    var calMenu by remember { mutableStateOf(false) }

    AlertDialog(onDismiss, title = { Text(if (isNew) t("New event") else t("Event")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(title, { title = it }, Modifier.fillMaxWidth(), label = { Text(t("Title")) }, singleLine = true)
                OutlinedTextField(place, { place = it }, Modifier.fillMaxWidth(), label = { Text(t("Place")) }, singleLine = true)
                // a new event lands on the calendar picked here: the one on this phone, or a server calendar such as Hearth's, which then carries it both ways
                if (isNew && choices.size > 1) Box {
                    OutlinedButton({ calMenu = true }) { Text(choices.firstOrNull { it.str("id") == calId }?.str("name") ?: t("Calendar")) }
                    DropdownMenu(calMenu, { calMenu = false }) { choices.forEach { c -> DropdownMenuItem({ Text(c.str("name")) }, { calId = c.str("id"); calMenu = false }) } }
                }
                Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) { Switch(allDay, { allDay = it }); Spacer(Modifier.width(8.dp)); Text(t("All day")) }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton({ DatePickerDialog(ctx, { _, y, mo, d -> val len = Duration.between(start, end); start = start.withYear(y).withMonth(mo + 1).withDayOfMonth(d); end = start.plus(len) }, start.year, start.monthValue - 1, start.dayOfMonth).show() }) {
                        Text(start.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(Locale.getDefault()))) }
                    if (!allDay) OutlinedButton({ TimePickerDialog(ctx, { _, h, mi -> val len = Duration.between(start, end); start = start.withHour(h).withMinute(mi); end = start.plus(len) }, start.hour, start.minute, android.text.format.DateFormat.is24HourFormat(ctx)).show() }) {
                        Text(timeText(start.format(DateTimeFormatter.ISO_OFFSET_DATE_TIME))) }
                }
                if (!allDay) OutlinedButton({ TimePickerDialog(ctx, { _, h, mi -> var x = start.withHour(h).withMinute(mi); if (!x.isAfter(start)) x = x.plusDays(1); end = x }, end.hour, end.minute, android.text.format.DateFormat.is24HourFormat(ctx)).show() }) {
                    Text(t("Ends") + " " + timeText(end.format(DateTimeFormatter.ISO_OFFSET_DATE_TIME))) }
                Box {
                    OutlinedButton({ leadMenu = true }) { Text(leadLabel(lead)) }
                    DropdownMenu(leadMenu, { leadMenu = false }) { leads.forEach { n -> DropdownMenuItem({ Text(leadLabel(n)) }, { lead = n; leadMenu = false }) } }
                }
                if (isNew) Box {
                    OutlinedButton({ repMenu = true }) { Text(t(repeatChoices.first { it.first == freq }.second)) }
                    DropdownMenu(repMenu, { repMenu = false }) { repeatChoices.forEach { (k, v) -> DropdownMenuItem({ Text(t(v)) }, { freq = k; repMenu = false }) } }
                } else if (repeatsNow) Text(t("This event repeats. Saving asks which ones you mean."), style = MaterialTheme.typography.bodySmall)
                OutlinedTextField(notes, { notes = it }, Modifier.fillMaxWidth(), label = { Text(t("Notes")) }, minLines = 2)
            }
        },
        confirmButton = {
            TextButton({
                val fmt = DateTimeFormatter.ISO_OFFSET_DATE_TIME
                val body = JSONObject().put("key", if (isNew) "" else e.str("key")).put("id", e.str("id")).put("calendar", calId)
                    .put("title", title.trim()).put("place", place).put("notes", notes).put("allDay", allDay)
                    .put("start", if (allDay) start.toLocalDate().toString() else start.format(fmt))
                    .put("end", if (allDay) start.toLocalDate().plusDays(1).toString() else end.format(fmt))
                    .put("tz", CalZone.id.id)
                    .put("reminders", if (lead < 0) JSONArray() else JSONArray().put(lead))
                if (isNew && freq.isNotEmpty()) body.put("repeat", JSONObject().put("freq", freq).put("interval", 1))
                onSave(body, repeatsNow)
            }, enabled = title.isNotBlank()) { Text(t("Save")) }
        },
        dismissButton = { Row { if (!isNew) TextButton(onDelete) { Text(t("Remove")) }; TextButton(onDismiss) { Text(t("Cancel")) } } })
}
