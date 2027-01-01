package ai.embernet.halyard

import android.content.Intent
import android.net.Uri
import android.os.PowerManager
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONObject

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(m: Model) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var remove by remember { mutableStateOf<Acct?>(null) }
    var signOut by remember { mutableStateOf<Acct?>(null) }
    fun set(k: String, v: String) = scope.launch {
        try { Api.post("/api/settings", JSONObject().put(k, v)); if (k == "notifySound" && NotifySound.remember(ctx, v)) NotifySound.apply(ctx); m.refreshState() } catch (e: Exception) { m.say(e.message ?: "error") }
    }
    // Settings is a plain list of sections, each a title and a one line note, the same shape as Hearth's Settings. A section opens on its own page
    // with a breadcrumb ("Settings > Accounts") and a way back: the arrow in the bar and the phone's Back both return to the list.
    var sec by remember { mutableStateOf<SetSec?>(null) }
    BackHandler(enabled = sec != null) { sec = null }
    val title = sec?.let { t(it.title) }
    Scaffold(topBar = {
        TopAppBar(
            title = {
                if (title == null) Text(t("Settings"))
                else Column {
                    Text(t("Settings") + " > " + title, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(title)
                }
            },
            navigationIcon = { IconButton({ if (sec != null) sec = null else m.sub = Sub.None }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, if (sec != null) t("Back to Settings") else t("Back")) } })
    }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize().verticalScroll(rememberScrollState())) {
            when (sec) {
                null -> {
                    SetSec.values().forEach { x ->
                        ListItem(headlineContent = { Text(t(x.title), color = MaterialTheme.colorScheme.primary, fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold) },
                            supportingContent = { Text(t(x.note)) },
                            trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null) },
                            modifier = Modifier.clickableRow { sec = x })
                    }
                    HorizontalDivider()
                    Text("Halyard " + BuildConfig.VERSION_NAME, Modifier.padding(16.dp), style = MaterialTheme.typography.bodySmall)
                }
                SetSec.Accounts -> {
                    m.accounts.forEach { a ->
                        ListItem(headlineContent = { Text(a.email) }, supportingContent = { Text(if (a.needsSignIn) t("{x}: sign in again to get new mail.").replace("{x}", a.email) else if (a.lastError.isNotEmpty()) a.lastError else kindName(a.kind)) },
                            leadingContent = { Box(Modifier.size(14.dp).clip(CircleShape).background(acctColor(a))) },
                            trailingContent = {
                                Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                                    TextButton({ m.reauth = a }) { Text(t("Sign in again")) }
                                    if (!(a.needsSignIn && a.lastError.startsWith("Signed out"))) IconButton({ signOut = a }) { Icon(Icons.AutoMirrored.Filled.Logout, t("Sign out")) }
                                    IconButton({ remove = a }) { Icon(Icons.Filled.Delete, t("Remove")) }
                                }
                            })
                    }
                    ListItem(headlineContent = { Text(t("Add account")) }, leadingContent = { Icon(Icons.Filled.Add, null) }, modifier = Modifier.clickableRow { m.addingAccount = true })
                }
                SetSec.Mail -> {
                    SwitchRow(t("Notifications"), m.settings["notifications"] != "false") { set("notifications", if (it) "true" else "false") }
                    SwitchRow(t("Play a sound with notifications"), m.settings["notifySound"] != "false") { set("notifySound", if (it) "true" else "false") }
                    SwitchRow(t("Send messages as plain text"), m.settings["composeFormat"] == "plain") { set("composeFormat", if (it) "plain" else "html") }
                    SwitchRow(t("Conversations"), m.settings["conversations"] != "false") { set("conversations", if (it) "true" else "false"); m.reload() }
                    SwitchRow(t("Load images in messages"), m.settings["loadImages"] == "true") { set("loadImages", if (it) "true" else "false") }
                    SwitchRow(t("Archive after reply"), m.settings["archiveAfterReply"] == "true") { set("archiveAfterReply", if (it) "true" else "false") }
                }
                SetSec.Chat -> {
                    SwitchRow(t("Hide Chat"), m.settings["chatHidden"] == "true") { set("chatHidden", if (it) "true" else "false") }
                }
                SetSec.Background -> {
                    val pm = ctx.getSystemService(PowerManager::class.java)
                    val exempt = pm.isIgnoringBatteryOptimizations(ctx.packageName)
                    ListItem(headlineContent = { Text(if (exempt) t("Halyard stays connected") else t("Let Halyard stay connected")) },
                        supportingContent = { Text(t("Your phone may pause mail to save battery. Allowing Halyard keeps new mail arriving.")) },
                        leadingContent = { Icon(Icons.Filled.BatteryChargingFull, null) },
                        modifier = Modifier.clickableRow { if (!exempt) ctx.startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + ctx.packageName)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) })
                }
                SetSec.DefaultApp -> DefaultAppRow(m)
                SetSec.About -> AboutPanel()
            }
        }
    }
    signOut?.let { a ->
        AlertDialog({ signOut = null }, title = { Text(t("Sign out")) }, text = { Text(a.email + "\n" + t("Sign out of this account? Its mail stays on this computer, and you can sign in again later.")) },
            confirmButton = { TextButton({ m.signOut(a); signOut = null }) { Text(t("Sign out")) } }, dismissButton = { TextButton({ signOut = null }) { Text(t("Cancel")) } })
    }
    remove?.let { a ->
        AlertDialog({ remove = null }, title = { Text(t("Remove account")) }, text = { Text(a.email) },
            confirmButton = { TextButton({ m.removeAccount(a); remove = null }) { Text(t("Remove")) } }, dismissButton = { TextButton({ remove = null }) { Text(t("Cancel")) } })
    }
}

/** The sections of Settings: a title and a one line note each. The titles are the headings Settings has always had. */
private enum class SetSec(val title: String, val note: String) {
    Accounts("Accounts", "Sign in again, sign out, remove or add an account."),
    Mail("Mail", "Notifications, conversations, images and archiving after a reply."),
    Chat("Chat", "Hide the Chat tab when you do not use Hearth."),
    Background("New mail while the app is closed", "Keep Halyard connected so new mail arrives on time."),
    DefaultApp("Default app", "Open PDFs in Halyard by default."),
    About("About Halyard", "Version, license and the software Halyard is built with."),
}

private fun kindName(k: String) = when (k) { "google" -> "Gmail"; "microsoft" -> "Microsoft"; "imap" -> "IMAP"; "pop3" -> "POP3"; "jmap" -> "JMAP"; else -> k }

@Composable
private fun SwitchRow(label: String, on: Boolean, f: (Boolean) -> Unit) =
    ListItem(headlineContent = { Text(label) }, trailingContent = { Switch(on, f) })

private fun Modifier.clickableRow(f: () -> Unit) = this.then(Modifier.clickable { f() })

/** The PDF default: says where it stands and opens the system's own window to confirm it. */
@Composable
fun DefaultAppRow(m: Model) {
    val ctx = LocalContext.current
    val key = LifecycleResumeKey()
    val st = remember(key) { DefaultApp.state(ctx) }
    ListItem(headlineContent = { Text(t("Make Halyard the default app for PDFs")) },
        supportingContent = { Text(when (st) {
            DefaultApp.State.Halyard -> t("Halyard opens your PDFs by default.")
            DefaultApp.State.Other -> t("Another app opens your PDFs now. Halyard opens its settings so you can clear that default.")
            else -> t("Your phone asks you to confirm: pick Halyard, then tap Always.")
        }) },
        leadingContent = { Icon(Icons.Filled.PictureAsPdf, null) },
        modifier = Modifier.clickableRow { if (st != DefaultApp.State.Halyard) DefaultApp.choose(ctx) })
}

/** A value that changes each time the screen comes back, so the row reads the default again after the person returns from the system window. */
@Composable
fun LifecycleResumeKey(): Int {
    var n by remember { mutableIntStateOf(0) }
    val owner = LocalContext.current as androidx.lifecycle.LifecycleOwner
    DisposableEffect(owner) {
        val ob = androidx.lifecycle.LifecycleEventObserver { _, e -> if (e == androidx.lifecycle.Lifecycle.Event.ON_RESUME) n++ }
        owner.lifecycle.addObserver(ob)
        onDispose { owner.lifecycle.removeObserver(ob) }
    }
    return n
}

/** Asked once, after the first account is in: the system's own window confirms the choice, so nothing changes until the person taps Always. */
@Composable
fun DefaultAppOffer(m: Model) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var show by remember { mutableStateOf(true) }
    if (!show || m.accounts.isEmpty() || m.settings["defaultAppAsked"] == "true" || m.settings["defaultApp"] == "false" || DefaultApp.state(ctx) == DefaultApp.State.Halyard) return
    fun asked() { show = false; scope.launch { try { Api.post("/api/settings", JSONObject().put("defaultAppAsked", "true")); m.refreshState() } catch (_: Exception) {} } }
    AlertDialog({ asked() }, title = { Text(t("Make Halyard the default app for PDFs")) }, text = { Text(t("Your phone asks you to confirm: pick Halyard, then tap Always.")) },
        confirmButton = { TextButton({ asked(); DefaultApp.choose(ctx) }) { Text(t("Make Halyard the default app for PDFs")) } },
        dismissButton = { TextButton({ asked() }) { Text(t("Not now")) } })
}
