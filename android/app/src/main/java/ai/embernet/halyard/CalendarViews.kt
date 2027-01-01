package ai.embernet.halyard

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ChevronLeft
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.time.format.TextStyle as DowStyle
import java.time.temporal.TemporalAdjusters
import java.time.temporal.WeekFields
import java.util.Locale

/**
 * The calendar's four views, the same four the desktop and Hearth's own calendar keep: agenda (a list of what is coming, the one Hearth's
 * phone app has), day, week and month. An all-day event is a date, so it is read as the date it names and never moved by a zone; a timed one
 * is shown in the phone's own zone. Hearth's phone app has no drag, so none is offered here either; an event is changed by opening it.
 */
enum class CalView(val label: String) { Agenda("Agenda"), Day("Day"), Week("Week"), Month("Month") }

class Occ(val j: JSONObject, val s: ZonedDateTime, val e: ZonedDateTime, val allDay: Boolean, val color: Color) {
    val title: String get() = j.str("title")
    val first: LocalDate get() = s.toLocalDate()
    val last: LocalDate get() { val l = e.minusNanos(1).toLocalDate(); return if (l.isBefore(first)) first else l }
    fun on(d: LocalDate) = !d.isBefore(first) && !d.isAfter(last)
}

private val firstDow get() = WeekFields.of(Locale.getDefault()).firstDayOfWeek

fun buildOccs(events: List<JSONObject>, calendars: List<JSONObject>, fallback: Color): List<Occ> = events.mapNotNull { j ->
    runCatching {
        val all = j.optBoolean("allDay")
        var s = ZonedDateTime.parse(j.str("start")); var e = ZonedDateTime.parse(j.str("end"))
        if (!all) { s = s.withZoneSameInstant(ZoneId.systemDefault()); e = e.withZoneSameInstant(ZoneId.systemDefault()) }
        val c = calendars.firstOrNull { it.str("id") == j.str("calendar") }?.optString("color").orEmpty()
        Occ(j, s, e, all, runCatching { Color(android.graphics.Color.parseColor(c)) }.getOrDefault(fallback))
    }.getOrNull()
}

fun calRange(view: CalView, date: LocalDate): Pair<LocalDate, LocalDate> = when (view) {
    CalView.Month -> { val from = date.withDayOfMonth(1).with(TemporalAdjusters.previousOrSame(firstDow)); from to from.plusDays(42) }
    CalView.Week -> { val from = date.with(TemporalAdjusters.previousOrSame(firstDow)); from to from.plusDays(7) }
    CalView.Day -> date to date.plusDays(1)
    CalView.Agenda -> date to date.plusDays(60)
}

fun calStep(view: CalView, date: LocalDate, dir: Int): LocalDate = when (view) {
    CalView.Month -> date.plusMonths(dir.toLong())
    CalView.Week -> date.plusWeeks(dir.toLong())
    CalView.Day -> date.plusDays(dir.toLong())
    CalView.Agenda -> date.plusDays(30L * dir)
}

private fun title(view: CalView, date: LocalDate): String {
    val loc = Locale.getDefault()
    return when (view) {
        CalView.Month, CalView.Agenda -> date.format(DateTimeFormatter.ofPattern("LLLL yyyy", loc))
        CalView.Day -> date.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.FULL).withLocale(loc))
        CalView.Week -> { val (a, b) = calRange(CalView.Week, date); val f = DateTimeFormatter.ofPattern("MMM d", loc); a.format(f) + " - " + b.minusDays(1).format(f) + ", " + b.minusDays(1).year }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CalHeader(view: CalView, date: LocalDate, onView: (CalView) -> Unit, onStep: (Int) -> Unit, onToday: () -> Unit) {
    Column(Modifier.fillMaxWidth().padding(horizontal = 8.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton({ onStep(-1) }) { Icon(Icons.Filled.ChevronLeft, t("Earlier")) }
            Text(title(view, date), Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            IconButton({ onStep(1) }) { Icon(Icons.Filled.ChevronRight, t("Later")) }
            TextButton(onToday) { Text(t("Today")) }
        }
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            for (v in CalView.values()) FilterChip(view == v, { onView(v) }, { Text(t(v.label)) })
        }
    }
}

@Composable
private fun Dot(c: Color, size: Int = 6) = Box(Modifier.size(size.dp).clip(CircleShape).background(c))

/** One line of a list: what, when, where, with the calendar's color beside it. */
@Composable
fun OccRow(o: Occ, onOpen: (JSONObject) -> Unit) {
    val whenText = if (o.allDay) t("All day") else timeOf(o.s) + " to " + timeOf(o.e)
    ListItem(
        headlineContent = { Text(o.title) },
        supportingContent = { Text(listOf(whenText, o.j.str("place")).filter { it.isNotEmpty() }.joinToString(", ")) },
        leadingContent = { Dot(o.color, 12) },
        trailingContent = {
            Row {
                if (o.j.optString("repeats").isNotEmpty()) Icon(Icons.Filled.Repeat, t("Repeats"))
                if ((o.j.optJSONArray("reminders")?.length() ?: 0) > 0) Icon(Icons.Filled.NotificationsActive, t("Reminder"))
            }
        },
        modifier = Modifier.clickable(enabled = !o.j.optBoolean("holiday")) { onOpen(o.j) },
    )
}

private fun timeOf(z: ZonedDateTime): String = z.format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(Locale.getDefault()))

@Composable
fun AgendaList(occ: List<Occ>, from: LocalDate, emptyNote: Boolean = true, onOpen: (JSONObject) -> Unit) {
    val days = occ.filter { !it.last.isBefore(from) }.groupBy { maxOf(it.first, from) }.toSortedMap()
    if (days.isEmpty()) { if (emptyNote) Text(t("Nothing in the next two months. Tap + to add an event."), Modifier.padding(16.dp)); return }
    LazyColumn(Modifier.fillMaxSize()) {
        for ((day, list) in days) {
            item(key = "d$day") {
                Text(day.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.FULL).withLocale(Locale.getDefault())), Modifier.padding(start = 16.dp, top = 12.dp, bottom = 4.dp),
                    style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary)
            }
            items(list.sortedWith(compareBy({ !it.allDay }, { it.s })), key = { it.j.str("key") + it.j.str("start") }) { o -> OccRow(o, onOpen) }
        }
    }
}

@Composable
fun MonthView(date: LocalDate, occ: List<Occ>, picked: LocalDate, wide: Boolean, onPick: (LocalDate) -> Unit, onOpen: (JSONObject) -> Unit) {
    val today = LocalDate.now()
    val start = date.withDayOfMonth(1).with(TemporalAdjusters.previousOrSame(firstDow))
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth()) {
            for (i in 0 until 7) Text(start.plusDays(i.toLong()).dayOfWeek.getDisplayName(DowStyle.SHORT, Locale.getDefault()), Modifier.weight(1f).padding(vertical = 4.dp),
                style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        }
        Column(if (wide) Modifier.weight(1f) else Modifier.height((6 * 52).dp)) {
            for (w in 0 until 6) Row(Modifier.fillMaxWidth().weight(1f)) {
                for (i in 0 until 7) {
                    val d = start.plusDays((w * 7 + i).toLong())
                    val list = occ.filter { it.on(d) }.sortedWith(compareBy({ !it.allDay }, { it.s }))
                    val other = d.month != date.month
                    Column(Modifier.weight(1f).fillMaxHeight().padding(1.dp).clip(RoundedCornerShape(6.dp))
                        .background(if (d == picked) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surface)
                        .clickable { onPick(d) }.padding(2.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                        Box(Modifier.size(24.dp).clip(CircleShape).background(if (d == today) MaterialTheme.colorScheme.primary else Color.Transparent), contentAlignment = Alignment.Center) {
                            Text(d.dayOfMonth.toString(), fontSize = 12.sp, color = if (d == today) MaterialTheme.colorScheme.onPrimary else if (other) MaterialTheme.colorScheme.outline else MaterialTheme.colorScheme.onSurface)
                        }
                        if (wide) {
                            for (o in list.take(3)) Text(o.title, Modifier.fillMaxWidth().padding(top = 1.dp).clip(RoundedCornerShape(3.dp)).background(o.color.copy(alpha = 0.25f)).clickable { onOpen(o.j) }.padding(horizontal = 3.dp),
                                fontSize = 11.sp, maxLines = 1, overflow = TextOverflow.Ellipsis, color = MaterialTheme.colorScheme.onSurface)
                            if (list.size > 3) Text("+" + (list.size - 3), fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        } else if (list.isNotEmpty()) {
                            Row(Modifier.padding(top = 3.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) { for (o in list.take(3)) Dot(o.color) }
                        }
                    }
                }
            }
        }
        if (!wide) {
            HorizontalDivider()
            AgendaList(occ.filter { it.on(picked) }, picked, false, onOpen)
        }
    }
}

private val hourH = 56.dp
private val gutter = 44.dp

@Composable
fun HourGrid(days: List<LocalDate>, occ: List<Occ>, onOpen: (JSONObject) -> Unit) {
    val today = LocalDate.now()
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth()) {
            Spacer(Modifier.width(gutter))
            for (d in days) Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally) {
                Text(d.dayOfWeek.getDisplayName(DowStyle.SHORT, Locale.getDefault()), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Box(Modifier.size(28.dp).clip(CircleShape).background(if (d == today) MaterialTheme.colorScheme.primary else Color.Transparent), contentAlignment = Alignment.Center) {
                    Text(d.dayOfMonth.toString(), fontSize = 14.sp, color = if (d == today) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface)
                }
            }
        }
        if (occ.any { it.allDay && days.any { d -> it.on(d) } }) Row(Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
            Spacer(Modifier.width(gutter))
            for (d in days) Column(Modifier.weight(1f).padding(horizontal = 1.dp), verticalArrangement = Arrangement.spacedBy(1.dp)) {
                for (o in occ.filter { it.allDay && it.on(d) }.take(3)) Text(o.title, Modifier.fillMaxWidth().clip(RoundedCornerShape(3.dp)).background(o.color.copy(alpha = 0.3f)).clickable { onOpen(o.j) }.padding(horizontal = 3.dp),
                    fontSize = 11.sp, maxLines = 1, overflow = TextOverflow.Ellipsis, color = MaterialTheme.colorScheme.onSurface)
            }
        }
        HorizontalDivider()
        val scroll = rememberScrollState(with(LocalDensity.current) { (hourH * 7).roundToPx() })
        Row(Modifier.fillMaxWidth().weight(1f).verticalScroll(scroll)) {
            Column(Modifier.width(gutter)) {
                for (h in 0 until 24) Box(Modifier.height(hourH)) {
                    if (h > 0) Text(String.format(Locale.getDefault(), "%02d:00", h), Modifier.padding(start = 4.dp), fontSize = 10.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            for (d in days) DayColumn(d, occ.filter { !it.allDay && it.on(d) }, d == today, onOpen, Modifier.weight(1f))
        }
    }
}

@Composable
private fun DayColumn(d: LocalDate, list: List<Occ>, isToday: Boolean, onOpen: (JSONObject) -> Unit, modifier: Modifier) {
    BoxWithConstraints(modifier.height(hourH * 24)) {
        val width = maxWidth
        Column { for (h in 0 until 24) Box(Modifier.height(hourH)) { HorizontalDivider() } }
        // overlapping events share the width of the day, each in its own lane
        val sorted = list.sortedBy { it.s }
        val laneEnd = ArrayList<Int>()
        val placed = sorted.map { o ->
            val sMin = if (o.first.isBefore(d)) 0 else o.s.hour * 60 + o.s.minute
            val eMin = if (o.last.isAfter(d)) 1440 else maxOf(o.e.hour * 60 + o.e.minute, sMin + 30)
            var lane = laneEnd.indexOfFirst { it <= sMin }
            if (lane < 0) { laneEnd.add(eMin); lane = laneEnd.size - 1 } else laneEnd[lane] = eMin
            Triple(o, lane, sMin to eMin)
        }
        val lanes = maxOf(1, laneEnd.size)
        val laneW = width / lanes
        for ((o, lane, span) in placed) {
            Row(Modifier.offset(x = laneW * lane, y = hourH * (span.first / 60f)).width(laneW).height(hourH * ((span.second - span.first) / 60f)).padding(1.dp)
                .clip(RoundedCornerShape(4.dp)).background(o.color.copy(alpha = 0.25f)).clickable { onOpen(o.j) }) {
                Box(Modifier.width(3.dp).fillMaxHeight().background(o.color))
                Text(o.title, Modifier.padding(2.dp), fontSize = 11.sp, overflow = TextOverflow.Ellipsis, color = MaterialTheme.colorScheme.onSurface)
            }
        }
        if (isToday) { val now = ZonedDateTime.now(); Box(Modifier.offset(y = hourH * ((now.hour * 60 + now.minute) / 60f)).fillMaxWidth().height(2.dp).background(Color(0xFFD93025))) }
    }
}

/** The tablet's left panel: a small month to jump by, and the calendars with their colors. */
@Composable
fun CalSide(date: LocalDate, picked: LocalDate, calendars: List<JSONObject>, onPick: (LocalDate) -> Unit, onMonth: (Int) -> Unit) {
    val today = LocalDate.now()
    val start = date.withDayOfMonth(1).with(TemporalAdjusters.previousOrSame(firstDow))
    Column(Modifier.width(264.dp).fillMaxHeight().padding(8.dp).verticalScroll(rememberScrollState())) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(date.format(DateTimeFormatter.ofPattern("LLLL yyyy", Locale.getDefault())), Modifier.weight(1f), style = MaterialTheme.typography.titleSmall)
            IconButton({ onMonth(-1) }) { Icon(Icons.Filled.ChevronLeft, t("Earlier")) }
            IconButton({ onMonth(1) }) { Icon(Icons.Filled.ChevronRight, t("Later")) }
        }
        for (w in 0 until 6) Row(Modifier.fillMaxWidth()) {
            for (i in 0 until 7) {
                val d = start.plusDays((w * 7 + i).toLong())
                Box(Modifier.weight(1f).height(34.dp).padding(1.dp).clip(CircleShape).background(if (d == today) MaterialTheme.colorScheme.primary else if (d == picked) MaterialTheme.colorScheme.secondaryContainer else Color.Transparent)
                    .clickable { onPick(d) }, contentAlignment = Alignment.Center) {
                    Text(d.dayOfMonth.toString(), fontSize = 12.sp, color = if (d == today) MaterialTheme.colorScheme.onPrimary else if (d.month != date.month) MaterialTheme.colorScheme.outline else MaterialTheme.colorScheme.onSurface)
                }
            }
        }
        Spacer(Modifier.height(12.dp))
        for (c in calendars.filter { !it.optBoolean("hidden") }) Row(Modifier.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            Dot(runCatching { Color(android.graphics.Color.parseColor(c.optString("color"))) }.getOrDefault(MaterialTheme.colorScheme.primary), 12)
            Spacer(Modifier.width(8.dp)); Text(c.str("name"), style = MaterialTheme.typography.bodyMedium)
        }
    }
}
