package ai.embernet.halyard

import android.Manifest
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Chat
import kotlinx.coroutines.delay
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.unit.dp

class MainActivity : ComponentActivity() {
    private val model: Model by viewModels()

    private val notifPermission = registerForActivityResult(ActivityResultContracts.RequestPermission()) {}

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        model.start()
        if (Build.VERSION.SDK_INT >= 33) notifPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        SyncService.start(this)
        handleIntent(intent)
        setContent { HalyardTheme { Root(model) } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIntent(intent)
    }

    private fun handleIntent(i: Intent?) {
        i ?: return
        // a chat notification opens the Chat tab
        if (i.getStringExtra("open") == "chat") { model.sub = Sub.None; model.tab = Section.Chat; i.removeExtra("open") }
        if (i.getStringExtra("open") == "calendar") { model.sub = Sub.None; model.tab = Section.Calendar; model.openEventTitle = i.getStringExtra("eventTitle"); model.openEventStart = i.getStringExtra("eventStart"); i.removeExtra("open"); i.removeExtra("eventTitle"); i.removeExtra("eventStart") }
        when (i.action) {
            Intent.ACTION_SENDTO, Intent.ACTION_VIEW -> {
                val d = i.data
                if (d != null && d.scheme == "mailto") {
                    val to = d.schemeSpecificPart.substringBefore("?")
                    val dr = Draft(to = Uri.decode(to), subject = d.getQueryParameter("subject") ?: "", body = d.getQueryParameter("body") ?: "")
                    model.compose(dr)
                } else if (d != null) {
                    model.openPdfUri(this, d)
                }
            }
            Intent.ACTION_SEND -> {
                val dr = Draft(subject = i.getStringExtra(Intent.EXTRA_SUBJECT) ?: "", body = i.getStringExtra(Intent.EXTRA_TEXT) ?: "")
                @Suppress("DEPRECATION")
                val u = i.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
                if (u != null) model.attachUri(this, dr, u)
                model.compose(dr)
            }
        }
        i.action = null
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Root(m: Model) {
    val wide = LocalConfiguration.current.screenWidthDp >= 600
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(m.toast) { m.toast?.let { snack.showSnackbar(it); m.toast = null } }
    val undo = m.undoId
    LaunchedEffect(undo) {
        if (undo != null) {
            val r = snack.showSnackbar(t("Sent"), actionLabel = t("Undo"), duration = SnackbarDuration.Short)
            if (r == SnackbarResult.ActionPerformed) m.undoSend()
        }
    }
    DefaultAppOffer(m)
    ReauthDialog(m)
    LaunchedEffect(Unit) { while (true) { m.chatRefresh(); delay(60_000) } }
    val hideChat = m.settings["chatHidden"] == "true"
    LaunchedEffect(hideChat) { if (hideChat && m.tab == Section.Chat) m.tab = Section.Mail }
    if (!m.ready) { Box(Modifier.fillMaxSize(), contentAlignment = androidx.compose.ui.Alignment.Center) { CircularProgressIndicator() }; return }
    when {
        m.addingAccount -> AddAccountScreen(m, firstRun = m.accounts.isEmpty())
        m.draft != null -> ComposeScreen(m, m.draft!!)
        m.pdf != null -> PdfScreen(m, m.pdf!!)
        m.sub != Sub.None -> {
            BackHandler { m.sub = Sub.None }
            when (m.sub) { Sub.Files -> FilesHome(m); Sub.HearthFiles -> FilesScreen(m); Sub.Scan -> ScanScreen(m); else -> SettingsScreen(m) }
        }
        else -> {
            val unread = m.folders.filter { it.role == "inbox" }.sumOf { it.unread }
            Scaffold(
                contentWindowInsets = WindowInsets(0, 0, 0, 0),
                snackbarHost = { SnackbarHost(snack) },
                bottomBar = {
                    if (!wide) {
                        // Five places read best on a phone: with more than five, the fifth is More and holds the rest (the "six" look is a saved choice, see ui.sixTabs)
                        val all = tabs(hideChat)
                        val six = androidx.compose.ui.platform.LocalContext.current.getSharedPreferences("ui", 0).getBoolean("sixTabs", false)
                        val split = all.size > 5 && !six
                        val shown = if (split) all.take(4) else all
                        val rest = if (split) all.drop(4) else emptyList()
                        var more by remember { mutableStateOf(false) }
                        NavigationBar {
                            for ((tb, ic, label) in shown) NavigationBarItem(selected = m.tab == tb, onClick = { m.tab = tb },
                                icon = { BadgedBox(badge = { val n = if (tb == Section.Mail) unread else if (tb == Section.Chat) m.chatUnread else 0; if (n > 0) Badge { Text(if (n > 99) "99+" else n.toString()) } }) { Icon(ic, label) } }, label = { Text(label, maxLines = 1) })
                            if (split) NavigationBarItem(selected = rest.any { it.first == m.tab }, onClick = { more = true },
                                icon = { Icon(Icons.Filled.MoreHoriz, t("More")) }, label = { Text(t("More"), maxLines = 1) })
                        }
                        if (more) ai.embernet.pdftools.HalyardSheet({ more = false }) {
                            for ((tb, ic, label) in rest) ListItem(headlineContent = { Text(label) }, leadingContent = { Icon(ic, null) },
                                modifier = Modifier.clickable { m.tab = tb; more = false })
                            Spacer(Modifier.height(24.dp))
                        }
                    }
                },
            ) { pad ->
                Row(Modifier.padding(pad).consumeWindowInsets(pad).fillMaxSize()) {
                    if (wide) NavigationRail {
                        Spacer(Modifier.height(8.dp))
                        for ((tb, ic, label) in tabs(hideChat)) NavigationRailItem(selected = m.tab == tb, onClick = { m.tab = tb },
                            icon = { BadgedBox(badge = { val n = if (tb == Section.Mail) unread else if (tb == Section.Chat) m.chatUnread else 0; if (n > 0) Badge { Text(if (n > 99) "99+" else n.toString()) } }) { Icon(ic, label) } }, label = { Text(label) })
                    }
                    Box(Modifier.weight(1f).fillMaxHeight().clipToBounds()) {
                        when (m.tab) {
                            Section.Mail -> MailScreen(m, wide)
                            Section.Chat -> ChatScreen(m)
                            Section.Calendar -> CalendarHome(m)
                            Section.Files -> FilesHome(m)
                            Section.Contacts -> ContactsScreen(m)
                            Section.Pdf -> PdfHome(m)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun tabs(hideChat: Boolean) = listOf(
    Triple(Section.Mail, Icons.Filled.Mail, t("Mail")),
    Triple(Section.Calendar, Icons.Filled.CalendarMonth, t("Calendar")),
    Triple(Section.Chat, Icons.AutoMirrored.Filled.Chat, t("Chat")),
    Triple(Section.Files, Icons.Filled.Folder, t("Files")),
    Triple(Section.Contacts, Icons.Filled.Contacts, t("Contacts")),
    Triple(Section.Pdf, Icons.Filled.PictureAsPdf, "PDF"),
).filter { !(hideChat && it.first == Section.Chat) }
