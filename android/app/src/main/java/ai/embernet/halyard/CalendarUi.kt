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
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.text.DateFormat
import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.util.Calendar
import java.util.Date

private class Ev(val j: JSONObject) {
    val summary get() = j.str("summary")
    val start get() = parseTime(j.str("start"))
    val end get() = parseTime(j.str("end"))
    val allDay get() = j.optBoolean("allDay")
    val location get() = j.str("location")
}

private fun rfc3339(ms: Long) = ZonedDateTime.ofInstant(Instant.ofEpochMilli(ms), ZoneId.systemDefault()).format(DateTimeFormatter.ISO_OFFSET_DATE_TIME)

/** What the account's calendar server holds, with the same accounts and servers desktop Halyard uses. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CalendarScreen(m: Model) {
    val scope = rememberCoroutineScope()
    var account by remember { mutableStateOf(m.accounts.firstOrNull()?.id ?: "") }
    var events by remember { mutableStateOf<List<Ev>>(emptyList()) }
    var cals by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var error by remember { mutableStateOf("") }
    var loading by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf<JSONObject?>(null) }
    var menu by remember { mutableStateOf(false) }

    fun load() = scope.launch {
        if (account.isEmpty()) return@launch
        loading = true; error = ""
        try {
            cals = Api.getArr("/api/calendars", "account" to account).objects()
            val from = System.currentTimeMillis() - 24 * 3600_000L
            events = Api.getArr("/api/calendar/events", "account" to account, "from" to rfc3339(from), "to" to rfc3339(from + 60L * 24 * 3600_000))
                .objects().map { Ev(it) }.sortedBy { it.start }
        } catch (e: Exception) { error = e.message ?: "error"; events = emptyList() }
        loading = false
    }
    LaunchedEffect(account) { load() }

    Scaffold(topBar = {
        TopAppBar(title = { Text(t("Calendar")) }, actions = {
            if (m.accounts.size > 1) Box {
                TextButton({ menu = true }) { Text(m.accounts.firstOrNull { it.id == account }?.email ?: "", maxLines = 1) }
                DropdownMenu(menu, { menu = false }) { m.accounts.forEach { a -> DropdownMenuItem({ Text(a.email) }, { account = a.id; menu = false }) } }
            }
            IconButton({ load() }) { Icon(Icons.Filled.Sync, t("Sync now")) }
        })
    }, floatingActionButton = {
        if (cals.isNotEmpty()) FloatingActionButton({ editing = JSONObject().put("accountId", account).put("calendar", cals.first().str("url")).put("start", rfc3339(System.currentTimeMillis() + 3600_000)).put("end", rfc3339(System.currentTimeMillis() + 7200_000)) }) { Icon(Icons.Filled.Add, t("New event")) }
    }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            if (loading) LinearProgressIndicator(Modifier.fillMaxWidth())
            if (error.isNotEmpty()) DavSetup(m, account, error) { load() }
            else if (events.isEmpty() && !loading) Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { Text(t("Nothing here"), color = MaterialTheme.colorScheme.onSurfaceVariant) }
            else LazyColumn(Modifier.fillMaxSize()) {
                var lastDay = ""
                items(events) { e ->
                    val day = DateFormat.getDateInstance(DateFormat.FULL).format(Date(e.start))
                    if (day != lastDay) { lastDay = day; Text(day, Modifier.padding(16.dp, 14.dp, 16.dp, 4.dp), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary) }
                    ListItem(
                        headlineContent = { Text(e.summary.ifEmpty { t("(no subject)") }, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        supportingContent = { Text((if (e.allDay) t("All day") else DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(e.start)) + " - " + DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(e.end))) + (if (e.location.isNotEmpty()) "  " + e.location else "")) },
                        modifier = Modifier.clickable { editing = e.j },
                    )
                }
            }
        }
    }
    editing?.let { ev -> EventDialog(m, ev, onDone = { editing = null; load() }) }
}

@Composable
fun DavSetup(m: Model, account: String, error: String, done: () -> Unit) {
    val scope = rememberCoroutineScope()
    var url by remember { mutableStateOf("") }
    var user by remember { mutableStateOf("") }
    var pass by remember { mutableStateOf("") }
    Column(Modifier.padding(24.dp).widthIn(max = 520.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(t("Your calendar and contacts live on a server. Enter its address and sign-in."))
        Text(error, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        OutlinedTextField(url, { url = it }, Modifier.fillMaxWidth(), label = { Text(t("Server address")) }, singleLine = true)
        OutlinedTextField(user, { user = it }, Modifier.fillMaxWidth(), label = { Text(t("User name")) }, singleLine = true)
        OutlinedTextField(pass, { pass = it }, Modifier.fillMaxWidth(), label = { Text(t("Password")) }, singleLine = true, visualTransformation = PasswordVisualTransformation())
        Button({ scope.launch { try { Api.post("/api/dav/set", JSONObject().put("AccountID", account).put("URL", url.trim()).put("User", user.trim()).put("Password", pass)); done() } catch (e: Exception) { m.say(e.message ?: "error") } } },
            Modifier.fillMaxWidth(), enabled = url.isNotBlank()) { Text(t("Connect")) }
    }
}

@Composable
private fun EventDialog(m: Model, ev: JSONObject, onDone: () -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var summary by remember { mutableStateOf(ev.str("summary")) }
    var location by remember { mutableStateOf(ev.str("location")) }
    var start by remember { mutableLongStateOf(parseTime(ev.str("start"))) }
    var end by remember { mutableLongStateOf(parseTime(ev.str("end"))) }
    val existing = ev.str("url").isNotEmpty()
    fun pick(cur: Long, set: (Long) -> Unit) {
        val c = Calendar.getInstance().apply { timeInMillis = cur }
        DatePickerDialog(ctx, { _, y, mo, d ->
            TimePickerDialog(ctx, { _, h, mi -> c.set(y, mo, d, h, mi); set(c.timeInMillis) }, c.get(Calendar.HOUR_OF_DAY), c.get(Calendar.MINUTE), android.text.format.DateFormat.is24HourFormat(ctx)).show()
        }, c.get(Calendar.YEAR), c.get(Calendar.MONTH), c.get(Calendar.DAY_OF_MONTH)).show()
    }
    val fmt = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT)
    AlertDialog(onDismissRequest = onDone, title = { Text(if (existing) t("Event") else t("New event")) }, text = {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(summary, { summary = it }, Modifier.fillMaxWidth(), label = { Text(t("Title")) }, singleLine = true)
            OutlinedTextField(location, { location = it }, Modifier.fillMaxWidth(), label = { Text(t("Where")) }, singleLine = true)
            OutlinedButton({ pick(start) { start = it; if (end <= it) end = it + 3600_000 } }, Modifier.fillMaxWidth()) { Text(t("Starts") + "  " + fmt.format(Date(start))) }
            OutlinedButton({ pick(end) { end = it } }, Modifier.fillMaxWidth()) { Text(t("Ends") + "  " + fmt.format(Date(end))) }
        }
    }, confirmButton = {
        TextButton({
            scope.launch {
                try {
                    val e = JSONObject(ev.toString()).put("summary", summary).put("location", location).put("start", rfc3339(start)).put("end", rfc3339(end))
                    Api.post("/api/calendar/save", JSONObject().put("accountId", ev.str("accountId")).put("calendar", ev.str("calendar")).put("event", e))
                    onDone()
                } catch (e: Exception) { m.say(e.message ?: "error") }
            }
        }, enabled = summary.isNotBlank()) { Text(t("Save")) }
    }, dismissButton = {
        Row {
            if (existing) TextButton({ scope.launch { try { Api.post("/api/calendar/delete", JSONObject().put("AccountID", ev.str("accountId")).put("URL", ev.str("url")).put("ETag", ev.str("etag"))); onDone() } catch (e: Exception) { m.say(e.message ?: "error") } } }) { Text(t("Delete")) }
            TextButton(onDone) { Text(t("Cancel")) }
        }
    })
}
