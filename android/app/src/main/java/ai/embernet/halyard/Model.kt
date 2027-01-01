package ai.embernet.halyard

import android.content.Context
import android.net.Uri
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import android.text.format.DateFormat
import java.util.Date

/** Conversations on one page of the list. */
const val PAGE = 100

data class Acct(val id: String, val kind: String, val email: String, val name: String, val color: String, val lastError: String, val needsSignIn: Boolean = false)
data class Folder(val id: String, val accountId: String, val remoteId: String, val name: String, val role: String, val unread: Int, val total: Int, val isLabel: Boolean)
data class Thr(val id: String, val accountId: String, val subject: String, val snippet: String, val people: List<String>, val date: Long, val count: Int, val unread: Int, val starred: Boolean, val attach: Boolean)
data class Att(val id: String, val filename: String, val type: String, val size: Long, val inline: Boolean)
data class Msg(
    val id: String, val accountId: String, val remoteId: String, val threadId: String, val subject: String,
    val fromName: String, val fromEmail: String, val to: List<String>, val cc: List<String>, val date: Long,
    val text: String, val html: String, val messageId: String, val references: List<String>, val read: Boolean,
    val starred: Boolean, val attachments: List<Att>,
)

fun JSONObject.str(k: String) = if (isNull(k)) "" else optString(k, "")

fun parseAcct(o: JSONObject) = Acct(o.str("id"), o.str("kind"), o.str("email"), o.str("name"), o.str("color"), o.str("lastError"), o.optBoolean("needsSignIn"))
fun parseFolder(o: JSONObject) = Folder(o.str("id"), o.str("accountId"), o.str("remoteId"), o.str("name"), o.str("role"), o.optInt("unread"), o.optInt("total"), o.optBoolean("isLabel"))
fun parseThread(o: JSONObject) = Thr(
    o.str("id"), o.str("accountId"), o.str("subject"), o.str("snippet"),
    o.optJSONArray("participants")?.strings() ?: emptyList(), parseTime(o.str("date")), o.optInt("count", 1), o.optInt("unread"),
    o.optBoolean("starred"), o.optBoolean("hasAttachments"),
)
fun addr(o: JSONObject?) = if (o == null) "" else o.str("email").let { e -> o.str("name").let { n -> if (n.isEmpty()) e else "$n <$e>" } }
fun parseMsg(o: JSONObject): Msg {
    fun list(k: String) = o.optJSONArray(k)?.objects()?.map { addr(it) } ?: emptyList()
    val from = o.optJSONObject("from")
    return Msg(
        o.str("id"), o.str("accountId"), o.str("remoteId"), o.str("threadId"), o.str("subject"),
        from?.str("name") ?: "", from?.str("email") ?: "", list("to"), list("cc"), parseTime(o.str("date")),
        o.str("bodyText"), o.str("bodyHtml"), o.str("messageId"), o.optJSONArray("references")?.strings() ?: emptyList(),
        o.optBoolean("read"), o.optBoolean("starred"),
        o.optJSONArray("attachments")?.objects()?.map { Att(it.str("id"), it.str("filename"), it.str("contentType"), it.optLong("size"), it.optBoolean("inline")) } ?: emptyList(),
    )
}

fun parseTime(s: String): Long = try {
    java.time.OffsetDateTime.parse(s).toInstant().toEpochMilli()
} catch (_: Exception) { 0L }

/** Times are shown on the 24-hour clock in the phone's own zone, whatever the phone's clock setting: 19:30, never 7:30 PM. */
val time24: java.text.DateFormat get() = java.text.SimpleDateFormat(DateFormat.getBestDateTimePattern(java.util.Locale.getDefault(), "Hm"), java.util.Locale.getDefault())
val dateTime24: java.text.DateFormat get() = java.text.SimpleDateFormat(DateFormat.getBestDateTimePattern(java.util.Locale.getDefault(), "yMMMdHm"), java.util.Locale.getDefault())

fun whenText(ms: Long): String {
    if (ms == 0L) return ""
    val now = System.currentTimeMillis()
    val d = Date(ms)
    return if (now - ms < 20 * 3600_000L) time24.format(d) else java.text.DateFormat.getDateInstance(java.text.DateFormat.MEDIUM).format(d)
}

/** The four places on the bottom bar. */
enum class Section { Mail, Chat, Calendar, Files, Contacts, Pdf }

/** Screens opened from inside a place, with a way back. */
enum class Sub { None, Files, HearthFiles, Scan, Settings }

/** A message being written. */
class Draft(var accountId: String = "", var to: String = "", var cc: String = "", var subject: String = "", var body: String = "",
            var inReplyTo: String = "", var references: String = "", var threadHint: String = "") {
    val files = mutableStateListOf<Api.Part>()
}

class Model : ViewModel() {
    var ready by mutableStateOf(false)
    var accounts by mutableStateOf<List<Acct>>(emptyList())
    var folders by mutableStateOf<List<Folder>>(emptyList())
    var settings by mutableStateOf<Map<String, String>>(emptyMap())
    var tab by mutableStateOf(Section.Mail)
    /** A reminder that was tapped names its event, and the calendar opens it. */
    var openEventTitle by mutableStateOf<String?>(null)
    var openEventStart by mutableStateOf<String?>(null)
    var sub by mutableStateOf(Sub.None)
    var accountFilter by mutableStateOf("") // empty is every account
    var folderRole by mutableStateOf("inbox")
    var folderId by mutableStateOf("")
    var query by mutableStateOf("")
    var threads by mutableStateOf<List<Thr>>(emptyList())
    /** The list shows 100 conversations a page: the page the person is on (from 0) and how many conversations there are in all. */
    var page by mutableStateOf(0)
    var total by mutableStateOf(0)
    /** The account whose sign in is being redone, while its dialog is up. */
    var reauth by mutableStateOf<Acct?>(null)
    var loading by mutableStateOf(false)
    var syncing by mutableStateOf(false)
    var syncText by mutableStateOf("")
    /** While an account loads its mail page by page (a first sync of a big mailbox), how far it has got; empty otherwise. */
    var loadText by mutableStateOf("")
    var openThread by mutableStateOf<Thr?>(null)
    var messages by mutableStateOf<List<Msg>>(emptyList())
    var draft by mutableStateOf<Draft?>(null)
    var addingAccount by mutableStateOf(false)
    var toast by mutableStateOf<String?>(null)
    var outbox by mutableStateOf<List<JSONObject>>(emptyList())
    var undoId by mutableStateOf<String?>(null)
    var pdf by mutableStateOf<PdfDoc?>(null)
    var hearth by mutableStateOf<JSONObject?>(null)
    /** Hearth's own unread count for the one chat, the number on the Chat tab. */
    var chatUnread by mutableStateOf(0)
    /** What Hearth, Thoth, EmberOps and University hold for a search, for Fireball staff only; the core answers nothing to anyone else. Each row is group label, title, address. */
    var uni by mutableStateOf<List<Triple<String, String, String>>>(emptyList())
    /** A message being written when the person went off to scan or sign something for it. */
    var pendingDraft by mutableStateOf<Draft?>(null)
    private var eventSeq = 0
    private val toldFailed = mutableSetOf<String>()
    private var poller: Job? = null

    fun start() {
        viewModelScope.launch {
            try { Core.start(App.instance) } catch (e: Exception) { toast = e.message; return@launch }
            refreshState()
            ready = true
            if (accounts.isEmpty() && !App.instance.getSharedPreferences("ui", 0).getBoolean("noMail", false)) addingAccount = true
            reload()
            pollEvents()
        }
    }

    fun say(s: String) { toast = s }

    suspend fun refreshState() {
        try {
            val st = Api.getObj("/api/state")
            accounts = st.getJSONArray("accounts").objects().map(::parseAcct)
            folders = st.getJSONArray("folders").objects().map(::parseFolder)
            outbox = st.optJSONArray("outbox")?.objects() ?: emptyList()
            // a message that could not be sent says why, once
            outbox.filter { it.str("state") == "failed" && it.str("id") !in toldFailed }.forEach { toldFailed.add(it.str("id")); say(t("Could not send") + ": " + it.str("error").ifEmpty { it.str("subject") }) }
            val s = st.getJSONObject("settings")
            settings = s.keys().asSequence().associateWith { s.getString(it) }
        } catch (e: Exception) { say(e.message ?: "error") }
    }

    fun reload() {
        viewModelScope.launch {
            loading = true
            try {
                val folder = if (query.isNotEmpty()) "" else folderFor()
                val want: Array<Pair<String, Any?>> = arrayOf("account" to accountFilter, "folder" to folder, "q" to if (query.isEmpty() && folderRole == "starred" && folderId.isEmpty()) "is:starred" else query,
                    "flat" to if (settings["conversations"] == "false") "1" else "")
                total = Api.getObj("/api/threads/count", *want).optInt("total")
                val pages = maxOf(1, (total + PAGE - 1) / PAGE)
                if (page > pages - 1) page = pages - 1
                threads = Api.getArr("/api/threads", *want, "limit" to PAGE, "offset" to page * PAGE).objects().map(::parseThread)
            } catch (e: Exception) { say(e.message ?: "error") }
            loading = false
        }
    }

    /** What the thread list asks for: a folder id, or "role:inbox" for that role across the chosen accounts. */
    private fun folderFor(): String = when {
        folderId.isNotEmpty() -> folderId
        folderRole == "starred" || folderRole == "snoozed" -> if (folderRole == "starred") "" else "snoozed"
        else -> "role:$folderRole"
    }

    /** Closing a conversation brings the list up to date: mail may have arrived while it was open. */
    fun closeThread() { openThread = null; reload() }

    fun gotoPage(n: Int) { page = maxOf(0, n); reload() }

    fun pickRole(role: String) { page = 0; folderRole = role; folderId = ""; openThread = null; reload() }
    fun pickFolder(f: Folder) { page = 0; folderId = f.id; folderRole = f.role; accountFilter = f.accountId; openThread = null; reload() }
    fun pickAccount(id: String) { page = 0; accountFilter = id; folderId = ""; openThread = null; reload() }
    fun search(q: String) {
        page = 0; query = q; uni = emptyList(); reload()
        if (q.isBlank()) return
        viewModelScope.launch {
            try {
                val r = Api.getObj("/api/hearth/unified", "q" to q, timeoutMs = 20_000)
                val base = r.optString("base")
                val gs = r.optJSONArray("groups")?.objects() ?: emptyList()
                val rows = gs.flatMap { g -> (g.optJSONArray("items")?.objects() ?: emptyList()).take(8).map { i -> Triple(g.optString("label"), (i.optString("title") + i.optString("snippet").let { if (it.isEmpty()) "" else ": " + it }).replace(Regex("</?mark>"), ""), if (i.optBoolean("external")) i.optString("href") else base + i.optString("href")) } }
                if (query == q) uni = rows
            } catch (_: Exception) {}
        }
    }

    fun syncNow() {
        if (syncing) return
        viewModelScope.launch {
            syncing = true
            try { Api.post("/api/sync", timeoutMs = 300_000) } catch (e: Exception) { say(e.message ?: "error") }
            syncing = false
            refreshState(); reload()
        }
    }

    fun open(t: Thr) {
        openThread = t
        messages = emptyList()
        viewModelScope.launch {
            try {
                messages = Api.getArr("/api/thread", "id" to t.id).objects().map(::parseMsg)
                if (t.unread > 0) { act("read", listOf(t.id), quiet = true) }
            } catch (e: Exception) { say(e.message ?: "error") }
        }
    }

    fun act(kind: String, ids: List<String>, folder: String = "", quiet: Boolean = false) {
        val acct = ids.firstOrNull()?.substringBefore("/") ?: ""
        viewModelScope.launch {
            try {
                Api.post("/api/act", JSONObject().put("kind", kind).put("threadIds", JSONArray(ids)).put("folderId", folder).put("accountId", acct))
                if (!quiet && kind in setOf("archive", "trash", "spam", "move")) { openThread = null }
                refreshState(); reload()
            } catch (e: Exception) { say(e.message ?: "error") }
        }
    }

    /** Runs [then] on the newest message of [th], or on [only] when one message was named; reads the thread when it is not open. */
    fun withNewest(th: Thr, only: Msg?, then: (Msg) -> Unit) {
        if (only != null) { then(only); return }
        messages.lastOrNull { it.threadId == th.id }?.let { then(it); return }
        viewModelScope.launch {
            try { Api.getArr("/api/thread", "id" to th.id).objects().map(::parseMsg).lastOrNull()?.let(then) } catch (e: Exception) { say(e.message ?: "error") }
        }
    }

    fun compose(d: Draft = Draft()) {
        if (d.accountId.isEmpty()) d.accountId = accountFilter.ifEmpty { accounts.firstOrNull()?.id ?: "" }
        draft = d
        tab = Section.Mail
    }

    fun replyTo(m: Msg, all: Boolean) {
        val me = accounts.firstOrNull { it.id == m.accountId }?.email ?: ""
        val to = (listOf(m.fromEmail.ifEmpty { "" }) + if (all) m.to.map { it.substringAfter("<", it).trimEnd('>') } else emptyList()).filter { it.isNotEmpty() && !it.equals(me, true) }
        val cc = if (all) m.cc.map { it.substringAfter("<", it).trimEnd('>') }.filter { !it.equals(me, true) } else emptyList()
        val subj = if (m.subject.startsWith("Re:", true)) m.subject else "Re: ${m.subject}"
        compose(Draft(m.accountId, to.distinct().joinToString(", "), cc.joinToString(", "), subj, "\n\n" + t("On") + " " + whenText(m.date) + ", " + m.fromName.ifEmpty { m.fromEmail } + ":\n" +
            m.text.lines().take(200).joinToString("\n") { "> $it" }, m.messageId, (m.references + m.messageId).joinToString(" "), m.threadId))
    }

    fun forward(m: Msg) {
        val subj = if (m.subject.startsWith("Fwd:", true)) m.subject else "Fwd: ${m.subject}"
        val d = Draft(m.accountId, "", "", subj, "\n\n---------- " + t("Forwarded message") + " ----------\n" + t("From") + ": " + addr(JSONObject().put("name", m.fromName).put("email", m.fromEmail)) + "\n" + t("Subject") + ": " + m.subject + "\n\n" + m.text)
        compose(d)
    }

    fun send(d: Draft) {
        viewModelScope.launch {
            try {
                val j = JSONObject().put("accountId", d.accountId).put("to", d.to).put("cc", d.cc).put("subject", d.subject).put("bodyText", d.body).put("bodyHtml", bodyHtmlFor(settings["composeFormat"], d.body))
                    .put("inReplyTo", d.inReplyTo).put("references", d.references).put("threadHint", d.threadHint)
                val r = Api.send(j, d.files.toList())
                draft = null
                undoId = r.optString("id")
                val ms = r.optLong("undoMs", 0)
                say(t("Sent"))
                if (ms > 0) { delay(ms + 500) }
                if (undoId == r.optString("id")) undoId = null
                refreshState()
            } catch (e: Exception) { say(e.message ?: "error") }
        }
    }

    fun undoSend() {
        val id = undoId ?: return
        undoId = null
        viewModelScope.launch {
            try {
                val r = Api.post("/api/undo", JSONObject().put("ID", id))
                say(if (r.optBoolean("undone")) t("Undone") else t("Already sent"))
            } catch (e: Exception) { say(e.message ?: "error") }
        }
    }

    private suspend fun loadLine(): String = try {
        var done = 0
        var total = 0
        var any = false
        var note = ""
        for (a in Api.getObj("/api/syncstatus").optJSONArray("accounts")?.objects() ?: emptyList()) {
            val g = a.optJSONObject("progress") ?: continue
            if (!a.optBoolean("syncing")) continue
            any = true
            done += g.optInt("messages")
            total += g.optInt("messagesTotal")
            if (g.optString("note").isNotEmpty()) note = " " + t(if (g.optString("note") == "slow") "The server asked Halyard to slow down. Trying again in {n} seconds." else "The server did not answer. Trying again in {n} seconds.").replace("{n}", g.optInt("noteSecs").toString())
        }
        when {
            !any -> ""
            total > done -> t("Loading mail: {done} of {total}").replace("{done}", "%,d".format(done)).replace("{total}", "%,d".format(total)) + note
            else -> t("Loading mail: {done}").replace("{done}", "%,d".format(done)) + note
        }
    } catch (_: Exception) { "" }

    private fun pollEvents() {
        poller?.cancel()
        poller = viewModelScope.launch {
            while (true) {
                try {
                    val r = Api.getObj("/api/events", "since" to eventSeq, timeoutMs = 40_000)
                    eventSeq = r.optInt("seq", eventSeq)
                    val evs = r.optJSONArray("events")?.objects() ?: emptyList()
                    var changed = false
                    for (e in evs) {
                        when (e.str("type")) {
                            "new", "synced", "syncdone", "accounts", "outbox", "sent", "snooze" -> changed = true
                            "chat" -> chatRefresh()
                            "syncing" -> syncText = e.str("text")
                            "error" -> if (e.str("text").isNotEmpty()) syncText = e.str("text")
                        }
                    }
                    if (evs.any { it.str("type") in setOf("syncing", "synced", "syncdone") }) loadText = loadLine()
                    if (changed) { refreshState(); if (openThread == null) reload() }
                } catch (_: Exception) { delay(3000) }
            }
        }
    }

    // ---- accounts ----

    fun removeAccount(a: Acct) {
        viewModelScope.launch {
            try {
                Api.post("/api/accounts/remove", JSONObject().put("id", a.id))
                if (accountFilter == a.id) accountFilter = ""
                refreshState(); reload()
            } catch (e: Exception) { say(e.message ?: "error") }
        }
    }

    /** Forgets the saved sign in of an account and keeps its mail; the list then offers Sign in again. */
    fun signOut(a: Acct) {
        viewModelScope.launch {
            try { Api.post("/api/accounts/signout", JSONObject().put("id", a.id)); say(t("Signed out of {x}").replace("{x}", a.email)); refreshState() }
            catch (e: Exception) { say(e.message ?: "error") }
        }
    }

    fun signedInAgain(a: Acct) {
        viewModelScope.launch { say(t("Signed in again as {x}").replace("{x}", a.email)); reauth = null; refreshState(); reload(); try { Api.post("/api/sync") } catch (_: Exception) {} }
    }

    fun accountAdded() {
        viewModelScope.launch { refreshState(); addingAccount = false; reload() }
    }

    // ---- Hearth chat ----
    fun chatRefresh() {
        viewModelScope.launch {
            try {
                val r = Api.getObj("/api/hearth/chat", timeoutMs = 15_000)
                if (!r.optBoolean("connected")) chatUnread = 0 else if (!r.optBoolean("offline")) chatUnread = r.optInt("unread", 0)
            } catch (_: Exception) {}
        }
    }

    // ---- Hearth Files ----

    fun hearthStatus() {
        viewModelScope.launch {
            hearth = try { Api.getObj("/api/hearth/status") } catch (_: Exception) { JSONObject().put("connected", false) }
        }
    }

    fun uriName(ctx: Context, u: Uri): String {
        ctx.contentResolver.query(u, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) return c.getString(0) ?: "file"
        }
        return u.lastPathSegment ?: "file"
    }
}
