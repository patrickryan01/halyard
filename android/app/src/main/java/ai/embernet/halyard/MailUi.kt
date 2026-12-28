package ai.embernet.halyard

import android.content.Intent
import android.net.Uri
import android.webkit.WebView
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Reply
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import kotlinx.coroutines.launch

private val roles = listOf("inbox" to "Inbox", "starred" to "Starred", "snoozed" to "Snoozed", "sent" to "Sent", "drafts" to "Drafts", "archive" to "Archive", "spam" to "Spam", "trash" to "Trash")

fun acctColor(a: Acct?): Color = try { Color(android.graphics.Color.parseColor(a?.color ?: "#0f766e")) } catch (_: Exception) { Teal }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MailScreen(m: Model, wide: Boolean) {
    val drawer = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    ModalNavigationDrawer(drawerState = drawer, drawerContent = {
        ModalDrawerSheet(Modifier.widthIn(max = 320.dp)) {
            Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 12.dp)) {
                Text("Halyard", Modifier.padding(horizontal = 24.dp, vertical = 8.dp), style = MaterialTheme.typography.titleLarge)
                NavigationDrawerItem(label = { Text(t("All accounts")) }, selected = m.accountFilter.isEmpty(), onClick = { m.pickAccount(""); scope.launch { drawer.close() } },
                    modifier = Modifier.padding(horizontal = 12.dp))
                m.accounts.forEach { a ->
                    NavigationDrawerItem(label = { Text(a.email, maxLines = 1, overflow = TextOverflow.Ellipsis) }, selected = m.accountFilter == a.id,
                        icon = { Box(Modifier.size(12.dp).clip(CircleShape).background(acctColor(a))) },
                        onClick = { m.pickAccount(a.id); scope.launch { drawer.close() } }, modifier = Modifier.padding(horizontal = 12.dp))
                }
                HorizontalDivider(Modifier.padding(vertical = 8.dp))
                roles.forEach { (role, label) ->
                    val unread = if (role == "inbox") m.folders.filter { it.role == "inbox" && (m.accountFilter.isEmpty() || it.accountId == m.accountFilter) }.sumOf { it.unread } else 0
                    NavigationDrawerItem(label = { Text(t(label)) }, selected = m.folderId.isEmpty() && m.folderRole == role && m.query.isEmpty(),
                        badge = { if (unread > 0) Text(unread.toString()) },
                        onClick = { m.pickRole(role); scope.launch { drawer.close() } }, modifier = Modifier.padding(horizontal = 12.dp))
                }
                HorizontalDivider(Modifier.padding(vertical = 8.dp))
                NavigationDrawerItem(label = { Text(t("Settings")) }, selected = false, icon = { Icon(Icons.Filled.Settings, null) },
                    onClick = { m.sub = Sub.Settings; scope.launch { drawer.close() } }, modifier = Modifier.padding(horizontal = 12.dp))
                val custom = m.folders.filter { it.role == "" || it.role == "custom" }.filter { m.accountFilter.isEmpty() || it.accountId == m.accountFilter }
                if (custom.isNotEmpty()) HorizontalDivider(Modifier.padding(vertical = 8.dp))
                custom.forEach { f ->
                    NavigationDrawerItem(label = { Text(f.name) }, selected = m.folderId == f.id, badge = { if (f.unread > 0) Text(f.unread.toString()) },
                        onClick = { m.pickFolder(f); scope.launch { drawer.close() } }, modifier = Modifier.padding(horizontal = 12.dp))
                }
            }
        }
    }) {
        // two panes need room for a 380 dp list and a readable message, so a 7 inch tablet upright keeps one pane beside the rail
        val twoPane = wide && LocalConfiguration.current.screenWidthDp >= 840
        if (twoPane) {
            Row(Modifier.fillMaxSize()) {
                Box(Modifier.width(380.dp).fillMaxHeight()) { ThreadList(m, onMenu = { scope.launch { drawer.open() } }) }
                VerticalDivider()
                Box(Modifier.weight(1f).fillMaxHeight()) {
                    if (m.openThread != null) ThreadView(m, showBack = false) else Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text(t("Select a conversation"), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        } else {
            if (m.openThread != null) ThreadView(m, showBack = true) else ThreadList(m, onMenu = { scope.launch { drawer.open() } })
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun ThreadList(m: Model, onMenu: () -> Unit) {
    var q by remember { mutableStateOf(m.query) }
    var menuFor by remember { mutableStateOf("") }
    Scaffold(
        topBar = {
            Column {
                TopAppBar(
                    title = { Text(if (m.query.isNotEmpty()) t("Search") else roles.firstOrNull { it.first == m.folderRole }?.let { t(it.second) } ?: m.folders.firstOrNull { it.id == m.folderId }?.name ?: "") },
                    navigationIcon = { IconButton(onMenu) { Icon(Icons.Filled.Menu, t("Menu")) } },
                    actions = { IconButton({ m.syncNow() }) { if (m.syncing) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Icon(Icons.Filled.Sync, t("Sync now")) } },
                )
                OutlinedTextField(q, { q = it; if (it.isEmpty()) m.search("") }, Modifier.fillMaxWidth().padding(horizontal = 12.dp), singleLine = true,
                    placeholder = { Text(t("Search")) }, leadingIcon = { Icon(Icons.Filled.Search, null) },
                    keyboardOptions = KeyboardOptions(imeAction = androidx.compose.ui.text.input.ImeAction.Search),
                    keyboardActions = androidx.compose.foundation.text.KeyboardActions(onSearch = { m.search(q) }))
                m.accounts.firstOrNull { it.needsSignIn }?.let { a ->
                    Row(Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.errorContainer).padding(horizontal = 16.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text(t("{x}: sign in again to get new mail.").replace("{x}", a.email), Modifier.weight(1f), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onErrorContainer)
                        TextButton({ m.reauth = a }) { Text(t("Sign in again")) }
                    }
                }
                if (m.loadText.isNotEmpty()) Text(m.loadText, Modifier.padding(horizontal = 16.dp, vertical = 2.dp), style = MaterialTheme.typography.labelSmall)
                else if (m.syncText.isNotEmpty() && m.syncing) Text(m.syncText, Modifier.padding(horizontal = 16.dp, vertical = 2.dp), style = MaterialTheme.typography.labelSmall)
            }
        },
        floatingActionButton = { ExtendedFloatingActionButton(onClick = { m.compose() }, icon = { Icon(Icons.Filled.Edit, null) }, text = { Text(t("Compose")) }) },
    ) { pad ->
        if (m.threads.isEmpty() && m.uni.isEmpty() && !m.loading) {
            Box(Modifier.padding(pad).fillMaxSize(), contentAlignment = Alignment.Center) { Text(if (m.loadText.isNotEmpty()) t("Your mail is still loading. It appears here as it arrives.") else t("Nothing here"), color = MaterialTheme.colorScheme.onSurfaceVariant) }
        } else LazyColumn(Modifier.padding(pad).fillMaxSize()) {
            if (m.total > PAGE) item(key = "pager-top") { PagerRow(m) }
            items(m.threads, key = { it.id }) { th ->
                val a = m.accounts.firstOrNull { it.id == th.accountId }
                val sel = m.openThread?.id == th.id
                Row(
                    Modifier.fillMaxWidth().background(if (sel) MaterialTheme.colorScheme.primaryContainer else Color.Transparent)
                        .combinedClickable(onClick = { m.open(th) }, onLongClick = { menuFor = th.id })
                        .padding(horizontal = 16.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.Top,
                ) {
                    Box(Modifier.padding(top = 6.dp, end = 12.dp).size(10.dp).clip(CircleShape).background(if (m.accounts.size > 1) acctColor(a) else Color.Transparent))
                    Column(Modifier.weight(1f)) {
                        Row {
                            Text(th.people.joinToString(", ").ifEmpty { "" }, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis,
                                fontWeight = if (th.unread > 0) FontWeight.Bold else FontWeight.Normal)
                            Text(whenText(th.date), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Text(th.subject.ifEmpty { t("(no subject)") } + if (th.count > 1) "  (${th.count})" else "", maxLines = 1, overflow = TextOverflow.Ellipsis,
                            fontWeight = if (th.unread > 0) FontWeight.SemiBold else FontWeight.Normal)
                        Text(th.snippet, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (th.attach) Icon(Icons.Filled.AttachFile, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (th.starred) Icon(Icons.Filled.Star, null, Modifier.size(18.dp), tint = Color(0xFFF5B301))
                    ThreadMenu(m, th, menuFor == th.id) { menuFor = "" }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outline)
            }
            if (m.total > PAGE) item(key = "pager-bottom") { PagerRow(m) }
            if (m.uni.isNotEmpty()) {
                item { Text(t("More from Hearth, Thoth, EmberOps and University"), Modifier.padding(16.dp, 16.dp, 16.dp, 4.dp), style = MaterialTheme.typography.titleSmall) }
                items(m.uni) { (label, title, href) ->
                    val c = LocalContext.current
                    Column(Modifier.fillMaxWidth().clickable { c.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(href)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }.padding(horizontal = 16.dp, vertical = 8.dp)) {
                        Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
    }
}

/** Previous and next page of the list, with the page count: 100 conversations a page. */
@Composable
fun PagerRow(m: Model) {
    val pages = maxOf(1, (m.total + PAGE - 1) / PAGE)
    Row(Modifier.fillMaxWidth().padding(8.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
        TextButton({ m.gotoPage(m.page - 1) }, enabled = m.page > 0) { Text(t("Previous page")) }
        Text(t("Page {n} of {total}").replace("{n}", (m.page + 1).toString()).replace("{total}", pages.toString()), Modifier.padding(horizontal = 8.dp), style = MaterialTheme.typography.bodySmall)
        TextButton({ m.gotoPage(m.page + 1) }, enabled = m.page < pages - 1) { Text(t("Next page")) }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ThreadView(m: Model, showBack: Boolean) {
    val th = m.openThread ?: return
    BackHandler(showBack) { m.closeThread() }
    Scaffold(topBar = {
        TopAppBar(
            title = { Text(th.subject.ifEmpty { t("(no subject)") }, maxLines = 1, overflow = TextOverflow.Ellipsis) },
            navigationIcon = { if (showBack) IconButton({ m.closeThread() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, t("Back")) } },
            actions = {
                IconButton({ m.act("archive", listOf(th.id)) }) { Icon(Icons.Filled.Archive, t("Archive")) }
                IconButton({ m.act("trash", listOf(th.id)) }) { Icon(Icons.Filled.Delete, t("Delete")) }
                IconButton({ m.act(if (th.starred) "unstar" else "star", listOf(th.id)); m.openThread = th.copy(starred = !th.starred) }) {
                    Icon(if (th.starred) Icons.Filled.Star else Icons.Filled.StarBorder, t("Star"))
                }
                IconButton({ m.act("unread", listOf(th.id)); m.closeThread() }) { Icon(Icons.Filled.MarkEmailUnread, t("Unread")) }
            },
        )
    }) { pad ->
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            items(m.messages, key = { it.id }) { msg -> MessageCard(m, msg, expanded = msg == m.messages.last()) }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun MessageCard(m: Model, msg: Msg, expanded: Boolean) {
    var open by remember(msg.id) { mutableStateOf(expanded) }
    val ctx = LocalContext.current
    Column(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp).background(MaterialTheme.colorScheme.surface, MaterialTheme.shapes.medium)) {
        var msgMenu by remember { mutableStateOf(false) }
        Row(Modifier.fillMaxWidth().combinedClickable(onClick = { open = !open }, onLongClick = { msgMenu = true }).padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(msg.fromName.ifEmpty { msg.fromEmail }, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (open) Text(t("To") + ": " + msg.to.joinToString(", "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2)
                else Text(msg.text.lineSequence().firstOrNull { it.isNotBlank() } ?: "", maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall)
            }
            Text(whenText(msg.date), style = MaterialTheme.typography.labelSmall)
            (m.openThread?.takeIf { it.id == msg.threadId } ?: m.threads.firstOrNull { it.id == msg.threadId })?.let { th -> ThreadMenu(m, th, msgMenu, msg) { msgMenu = false } }
        }
        if (open) {
            if (msg.html.isNotBlank()) HtmlBody(m, msg) else SelectionContainer2 { Text(msg.text, Modifier.padding(12.dp)) }
            msg.attachments.filter { !it.inline || it.type == "application/pdf" }.forEach { a -> AttachmentRow(m, msg, a) }
            Row(Modifier.padding(8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton({ m.replyTo(msg, false) }) { Icon(Icons.AutoMirrored.Filled.Reply, null); Spacer(Modifier.width(6.dp)); Text(t("Reply")) }
                if (msg.to.size + msg.cc.size > 1) OutlinedButton({ m.replyTo(msg, true) }) { Text(t("Reply all")) }
                OutlinedButton({ m.forward(msg) }) { Text(t("Forward")) }
            }
        }
    }
}

@Composable
private fun SelectionContainer2(content: @Composable () -> Unit) = androidx.compose.foundation.text.selection.SelectionContainer(content = content)

@Composable
fun HtmlBody(m: Model, msg: Msg) {
    val ctx = LocalContext.current
    val dark = androidx.compose.foundation.isSystemInDarkTheme()
    val loadImages = m.settings["loadImages"] == "true"
    AndroidView(factory = { c ->
        WebView(c).apply {
            // mail never runs scripts here, and never reaches the network unless the person turned images on
            settings.javaScriptEnabled = false
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            settings.blockNetworkImage = !loadImages
            settings.builtInZoomControls = true
            settings.displayZoomControls = false
            settings.loadWithOverviewMode = true
            settings.useWideViewPort = true
            setBackgroundColor(android.graphics.Color.TRANSPARENT)
            webViewClient = object : android.webkit.WebViewClient() {
                override fun shouldOverrideUrlLoading(v: WebView, r: android.webkit.WebResourceRequest): Boolean {
                    val u = r.url
                    if (u.scheme == "mailto") { m.compose(Draft(to = u.schemeSpecificPart.substringBefore("?"))) }
                    else if (u.scheme == "http" || u.scheme == "https") ctx.startActivity(Intent(Intent.ACTION_VIEW, u).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                    return true
                }
            }
        }
    }, update = { w ->
        val css = if (dark) "<style>body{color:#e8ebf2;background:#1b1f27} a{color:#5fd0c3}</style>" else ""
        w.loadDataWithBaseURL(null, "<meta name=viewport content='width=device-width,initial-scale=1'>$css${msg.html}", "text/html", "utf-8", null)
    }, modifier = Modifier.fillMaxWidth().heightIn(min = 120.dp))
}

@Composable
fun AttachmentRow(m: Model, msg: Msg, a: Att) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    Row(Modifier.fillMaxWidth().clickable {
        scope.launch {
            try {
                val b = Api.bytes("/api/attachment", "account" to msg.accountId, "msg" to msg.remoteId, "att" to a.id, "name" to a.filename)
                if (a.type == "application/pdf" || a.filename.endsWith(".pdf", true)) m.openPdfBytes(ctx, a.filename.ifEmpty { "attachment.pdf" }, b, replyTo = msg)
                else shareBytes(ctx, a.filename, a.type, b)
            } catch (e: Exception) { m.say(e.message ?: "error") }
        }
    }.padding(horizontal = 12.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Icon(if (a.type == "application/pdf") Icons.Filled.PictureAsPdf else Icons.Filled.AttachFile, null)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) { Text(a.filename, maxLines = 1, overflow = TextOverflow.Ellipsis); Text(sizeText(a.size), style = MaterialTheme.typography.labelSmall) }
    }
}

fun sizeText(n: Long) = when { n > 1 shl 20 -> "%.1f MB".format(n / 1048576.0); n > 1024 -> "${n / 1024} KB"; else -> "$n B" }

fun shareBytes(ctx: android.content.Context, name: String, type: String, b: ByteArray) {
    val dir = java.io.File(ctx.cacheDir, "share").apply { mkdirs() }
    val f = java.io.File(dir, name.replace(Regex("[^A-Za-z0-9._ -]"), "_").ifEmpty { "file" }).apply { writeBytes(b) }
    val u = androidx.core.content.FileProvider.getUriForFile(ctx, ctx.packageName + ".files", f)
    ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_VIEW).setDataAndType(u, type.ifEmpty { "*/*" }).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION), name))
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ComposeScreen(m: Model, d: Draft) {
    var to by remember { mutableStateOf(d.to) }
    var cc by remember { mutableStateOf(d.cc) }
    var showCc by remember { mutableStateOf(d.cc.isNotEmpty()) }
    var subject by remember { mutableStateOf(d.subject) }
    var body by remember { mutableStateOf(d.body) }
    var from by remember { mutableStateOf(d.accountId) }
    var menu by remember { mutableStateOf(false) }
    val ctx = LocalContext.current
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { us -> us.forEach { m.attachUri(ctx, d, it) } }
    BackHandler { m.draft = null }
    fun sync() { d.to = to; d.cc = cc; d.subject = subject; d.body = body; d.accountId = from }
    Scaffold(topBar = {
        TopAppBar(title = { Text(t("Compose")) },
            navigationIcon = { IconButton({ m.draft = null }) { Icon(Icons.Filled.Close, t("Cancel")) } },
            actions = {
                IconButton({ pick.launch("*/*") }) { Icon(Icons.Filled.AttachFile, t("Attach")) }
                IconButton({ sync(); m.sub = Sub.Scan; m.pendingDraft = d; m.draft = null }) { Icon(Icons.Filled.DocumentScanner, t("Scan")) }
                IconButton({ sync(); m.send(d) }, enabled = to.isNotBlank()) { Icon(Icons.AutoMirrored.Filled.Send, t("Send")) }
            })
    }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize().imePadding().padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            if (m.accounts.size > 1) {
                Box {
                    TextButton({ menu = true }) { Text(t("From") + ": " + (m.accounts.firstOrNull { it.id == from }?.email ?: "")) }
                    DropdownMenu(menu, { menu = false }) { m.accounts.forEach { a -> DropdownMenuItem({ Text(a.email) }, { from = a.id; menu = false }) } }
                }
            }
            OutlinedTextField(to, { to = it }, Modifier.fillMaxWidth(), label = { Text(t("To")) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Email),
                trailingIcon = { TextButton({ showCc = !showCc }) { Text("Cc") } })
            if (showCc) OutlinedTextField(cc, { cc = it }, Modifier.fillMaxWidth(), label = { Text("Cc") }, singleLine = true)
            OutlinedTextField(subject, { subject = it }, Modifier.fillMaxWidth(), label = { Text(t("Subject")) }, singleLine = true)
            d.files.forEach { f ->
                AssistChip({ d.files.remove(f) }, label = { Text(f.name + "  " + sizeText(f.data.size.toLong())) }, trailingIcon = { Icon(Icons.Filled.Close, null, Modifier.size(16.dp)) })
            }
            // the body takes all the height left above the keyboard and the bar, so no empty screen sits under it
            OutlinedTextField(body, { body = it }, Modifier.fillMaxWidth().weight(1f).padding(bottom = 12.dp))
        }
    }
}

/** The long-press menu, the same list the web Halyard offers: reply, reply all, forward, move, label, read or unread, star, archive, delete. [only] is the one message a press on a message card names; a press on a row names the newest message. */
@Composable
fun ThreadMenu(m: Model, th: Thr, show: Boolean, only: Msg? = null, onClose: () -> Unit) {
    var pick by remember(show) { mutableStateOf("") }
    val mine = m.folders.filter { it.accountId == th.accountId }
    val targets = if (pick == "label") mine else mine.filter { !it.isLabel }
    DropdownMenu(show, { onClose() }) {
        if (pick.isEmpty()) {
            DropdownMenuItem({ Text(t("Reply")) }, { onClose(); m.withNewest(th, only) { m.replyTo(it, false) } })
            DropdownMenuItem({ Text(t("Reply all")) }, { onClose(); m.withNewest(th, only) { m.replyTo(it, true) } })
            DropdownMenuItem({ Text(t("Forward")) }, { onClose(); m.withNewest(th, only) { m.forward(it) } })
            DropdownMenuItem({ Text(t("Move to a folder")) }, { pick = "move" })
            DropdownMenuItem({ Text(t("Add a label or copy to a folder")) }, { pick = "label" })
            DropdownMenuItem({ Text(if (th.unread > 0) t("Mark as read") else t("Mark as unread")) }, { onClose(); m.act(if (th.unread > 0) "read" else "unread", listOf(th.id)) })
            DropdownMenuItem({ Text(starLabel(th.starred, t("Star"))) }, { onClose(); m.act(if (th.starred) "unstar" else "star", listOf(th.id), quiet = true) })
            DropdownMenuItem({ Text(t("Archive")) }, { onClose(); m.act("archive", listOf(th.id)) })
            DropdownMenuItem({ Text(t("Delete")) }, { onClose(); m.act("trash", listOf(th.id)) })
        } else {
            DropdownMenuItem({ Text(t("Back")) }, { pick = "" })
            targets.forEach { f -> DropdownMenuItem({ Text(f.name) }, { val k = pick; onClose(); m.act(k, listOf(th.id), folder = f.id) }) }
        }
    }
}

/** The star line of the long-press menu: the web menu shows the same word with a check mark while the conversation is starred. */
fun starLabel(starred: Boolean, word: String): String = if (starred) "\u2713 $word" else word
