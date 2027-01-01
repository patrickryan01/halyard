package ai.embernet.halyard

import android.content.Intent
import android.net.Uri
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.toggleable
import androidx.compose.ui.semantics.Role
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddAccountScreen(m: Model, firstRun: Boolean) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var email by remember { mutableStateOf("") }
    var found by remember { mutableStateOf<JSONObject?>(null) }
    var password by remember { mutableStateOf("") }
    var imapHost by remember { mutableStateOf("") }
    var smtpHost by remember { mutableStateOf("") }
    var username by remember { mutableStateOf("") }
    var imapPort by remember { mutableStateOf("993") }
    var smtpPort by remember { mutableStateOf("587") }
    var skipVerify by remember { mutableStateOf(false) }
    var smtpSsl by remember { mutableStateOf(false) }
    var imapSsl by remember { mutableStateOf(true) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    fun discover() = scope.launch {
        busy = true; error = ""
        try {
            val r = Api.post("/api/discover", JSONObject().put("email", email.trim()), timeoutMs = 30_000)
            found = r
            imapHost = r.optString("imapHost"); smtpHost = r.optString("smtpHost"); username = r.optString("username")
            if (r.optInt("imapPort") > 0) imapPort = r.optInt("imapPort").toString()
            if (r.optInt("smtpPort") > 0) smtpPort = r.optInt("smtpPort").toString()
            if (r.has("imapSecurity")) imapSsl = r.optString("imapSecurity") != "starttls"
            if (r.has("smtpSecurity")) smtpSsl = r.optString("smtpSecurity") == "ssl"
        } catch (e: Exception) {
            // no settings found for this address: let the person type them
            found = JSONObject().put("kind", "imap").put("provider", t("Enter your mail server settings"))
        }
        busy = false
    }

    fun signInMicrosoft() = scope.launch {
        busy = true; error = ""
        try {
            val s = Api.post("/api/accounts/oauth/start", JSONObject().put("kind", "microsoft"))
            CustomTabsIntent.Builder().build().launchUrl(ctx, Uri.parse(s.getString("url")))
            val id = s.getString("id")
            while (true) {
                val r = Api.post("/api/accounts/oauth/wait", JSONObject(), timeoutMs = 40_000, "id" to id).let { it }
                if (!r.optBoolean("pending", false)) break
            }
            m.accountAdded()
            ctx.startActivity(Intent(ctx, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT))
        } catch (e: Exception) { error = e.message ?: "error" }
        busy = false
    }

    fun addPassword() = scope.launch {
        busy = true; error = ""
        try {
            val f = found!!
            val kind = if (f.optString("kind") == "google") "imap" else f.optString("kind").ifEmpty { "imap" }
            val b = JSONObject().put("kind", kind).put("email", email.trim()).put("password", password).put("username", username)
                .put("imapHost", imapHost).put("imapPort", imapPort.toIntOrNull() ?: 993).put("imapSecurity", if (imapSsl) "ssl" else "starttls")
                .put("smtpHost", smtpHost).put("smtpPort", smtpPort.toIntOrNull() ?: 587).put("smtpSecurity", if (smtpSsl) "ssl" else "starttls")
                .put("skipVerify", skipVerify)
                .put("pop3Host", f.optString("pop3Host")).put("pop3Port", f.optInt("pop3Port")).put("pop3Security", f.optString("pop3Security"))
                .put("jmapUrl", f.optString("jmapUrl"))
            Api.post("/api/accounts/password", b, timeoutMs = 60_000)
            m.accountAdded()
        } catch (e: Exception) { error = e.message ?: "error" }
        busy = false
    }

    Scaffold(topBar = {
        if (!firstRun) TopAppBar(title = { Text(t("Add account")) }, navigationIcon = { TextButton({ m.addingAccount = false }) { Text(t("Cancel")) } })
    }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize().verticalScroll(rememberScrollState()).padding(24.dp).widthIn(max = 520.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            if (firstRun) {
                Image(painterResource(R.drawable.halyard_mark), null, Modifier.size(72.dp))
                Text("Halyard", style = MaterialTheme.typography.headlineMedium)
                Text(t("Email that does its job and gets out of the way."), color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            OutlinedTextField(email, { email = it; found = null }, Modifier.fillMaxWidth(), label = { Text(t("Email address")) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email), enabled = !busy)
            val f = found
            if (f == null) {
                Button({ discover() }, Modifier.fillMaxWidth(), enabled = email.contains("@") && !busy) { Text(t("Next")) }
                if (firstRun) TextButton({ App.instance.getSharedPreferences("ui", 0).edit().putBoolean("noMail", true).apply(); m.addingAccount = false }, Modifier.fillMaxWidth()) { Text(t("Use the calendar and files without mail")) }
            } else {
                val kind = f.optString("kind")
                if (f.optString("provider").isNotEmpty()) Text(f.optString("provider"), style = MaterialTheme.typography.titleSmall)
                if (kind == "microsoft") {
                    Button({ signInMicrosoft() }, Modifier.fillMaxWidth(), enabled = !busy) { Text(t("Sign in with Microsoft")) }
                } else {
                    if (kind == "google") Text(t("Gmail signs in with an app password. Turn on 2-Step Verification in your Google account, create an app password, and paste it here."),
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                    OutlinedTextField(password, { password = it }, Modifier.fillMaxWidth(), label = { Text(if (kind == "google") t("App password") else t("Password")) },
                        singleLine = true, visualTransformation = PasswordVisualTransformation(), enabled = !busy)
                    if (kind != "google" && kind != "jmap") {
                        OutlinedTextField(imapHost, { imapHost = it }, Modifier.fillMaxWidth(), label = { Text(t("Incoming server")) }, singleLine = true)
                        OutlinedTextField(imapPort, { imapPort = it }, Modifier.fillMaxWidth(), label = { Text(t("Incoming port")) }, singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            FilterChip(imapSsl, { imapSsl = true; if (imapPort == "143") imapPort = "993" }, label = { Text("SSL/TLS") })
                            FilterChip(!imapSsl, { imapSsl = false; if (imapPort == "993") imapPort = "143" }, label = { Text("STARTTLS") })
                        }
                        OutlinedTextField(smtpHost, { smtpHost = it }, Modifier.fillMaxWidth(), label = { Text(t("Outgoing server")) }, singleLine = true)
                        OutlinedTextField(smtpPort, { smtpPort = it }, Modifier.fillMaxWidth(), label = { Text(t("Outgoing port")) }, singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            FilterChip(smtpSsl, { smtpSsl = true; if (smtpPort == "587") smtpPort = "465" }, label = { Text("SSL/TLS") })
                            FilterChip(!smtpSsl, { smtpSsl = false; if (smtpPort == "465") smtpPort = "587" }, label = { Text("STARTTLS") })
                        }
                        Row(Modifier.toggleable(skipVerify, onValueChange = { skipVerify = it }, role = Role.Switch), verticalAlignment = Alignment.CenterVertically) { Switch(skipVerify, null); Spacer(Modifier.width(8.dp)); Text(t("Trust this server's certificate")) }
                        OutlinedTextField(username, { username = it }, Modifier.fillMaxWidth(), label = { Text(t("User name (if not the address)")) }, singleLine = true)
                    }
                    Button({ addPassword() }, Modifier.fillMaxWidth(), enabled = password.isNotEmpty() && !busy) { Text(t("Add account")) }
                }
            }
            if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
            if (error.isNotEmpty()) Text(error, color = MaterialTheme.colorScheme.error)
        }
    }
}

/**
 * Sign in again to an account whose saved sign in stopped working or was signed out. Google and Microsoft open the provider's own page
 * in a browser tab and wait; IMAP, JMAP and POP3 ask for the password. The mail already on the phone stays.
 */
@Composable
fun ReauthDialog(m: Model) {
    val a = m.reauth ?: return
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val oauth = a.kind == "google" || a.kind == "microsoft"
    var password by remember(a.id) { mutableStateOf("") }
    var busy by remember(a.id) { mutableStateOf(false) }
    var error by remember(a.id) { mutableStateOf("") }
    var waitId by remember(a.id) { mutableStateOf("") }
    if (oauth) LaunchedEffect(a.id) {
        try {
            val s = Api.post("/api/accounts/reauth", JSONObject().put("id", a.id))
            waitId = s.getString("id")
            CustomTabsIntent.Builder().build().launchUrl(ctx, Uri.parse(s.getString("url")))
            while (true) {
                val r = Api.post("/api/accounts/oauth/wait", JSONObject(), timeoutMs = 40_000, "id" to waitId)
                if (!r.optBoolean("pending", false)) break
            }
            m.signedInAgain(a)
            ctx.startActivity(Intent(ctx, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT))
        } catch (e: Exception) { error = e.message ?: "error" }
    }
    AlertDialog(
        onDismissRequest = { if (waitId.isNotEmpty()) scope.launch { try { Api.post("/api/accounts/oauth/cancel", JSONObject(), 20_000, "id" to waitId) } catch (_: Exception) {} }; m.reauth = null },
        title = { Text(t("Sign in again")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(a.email)
                if (oauth) { if (error.isEmpty()) Row(verticalAlignment = Alignment.CenterVertically) { CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp); Spacer(Modifier.width(8.dp)); Text(t("Waiting for you to approve in the browser...")) } }
                else OutlinedTextField(password, { password = it }, label = { Text(t("Password")) }, singleLine = true, visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
                if (error.isNotEmpty()) Text(error, color = MaterialTheme.colorScheme.error)
            }
        },
        confirmButton = {
            if (!oauth) TextButton({
                scope.launch {
                    busy = true; error = ""
                    try { Api.post("/api/accounts/reauth", JSONObject().put("id", a.id).put("password", password), timeoutMs = 60_000); m.signedInAgain(a) }
                    catch (e: Exception) { error = e.message ?: "error" }
                    busy = false
                }
            }, enabled = !busy && password.isNotEmpty()) { Text(t("Sign in again")) }
        },
        dismissButton = { TextButton({ m.reauth = null }) { Text(t("Cancel")) } },
    )
}
