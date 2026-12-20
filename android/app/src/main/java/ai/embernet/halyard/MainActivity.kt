package ai.embernet.halyard

import android.Manifest
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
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
    if (!m.ready) { Box(Modifier.fillMaxSize(), contentAlignment = androidx.compose.ui.Alignment.Center) { CircularProgressIndicator() }; return }
    when {
        m.addingAccount -> AddAccountScreen(m, firstRun = m.accounts.isEmpty())
        m.draft != null -> ComposeScreen(m, m.draft!!)
        m.pdf != null -> PdfScreen(m, m.pdf!!)
        else -> Scaffold(
            snackbarHost = { SnackbarHost(snack) },
            bottomBar = {
                if (!wide) NavigationBar {
                    for ((tb, ic, label) in tabs()) NavigationBarItem(selected = m.tab == tb, onClick = { m.tab = tb }, icon = { Icon(ic, label) }, label = { Text(label, maxLines = 1) })
                }
            },
        ) { pad ->
            Row(Modifier.padding(pad).fillMaxSize()) {
                if (wide) NavigationRail {
                    Spacer(Modifier.height(8.dp))
                    for ((tb, ic, label) in tabs()) NavigationRailItem(selected = m.tab == tb, onClick = { m.tab = tb }, icon = { Icon(ic, label) }, label = { Text(label) })
                }
                Box(Modifier.weight(1f).fillMaxHeight()) {
                    when (m.tab) {
                        Section.Mail -> MailScreen(m, wide)
                        Section.Files -> FilesScreen(m)
                        Section.Pdf -> PdfHome(m)
                        Section.Scan -> ScanScreen(m)
                        Section.More -> SettingsScreen(m)
                    }
                }
            }
        }
    }
}

@Composable
private fun tabs() = listOf(
    Triple(Section.Mail, Icons.Filled.Mail, t("Mail")),
    Triple(Section.Files, Icons.Filled.Folder, t("Files")),
    Triple(Section.Pdf, Icons.Filled.PictureAsPdf, "PDF"),
    Triple(Section.Scan, Icons.Filled.DocumentScanner, t("Scan")),
    Triple(Section.More, Icons.Filled.MoreHoriz, t("Settings")),
)
