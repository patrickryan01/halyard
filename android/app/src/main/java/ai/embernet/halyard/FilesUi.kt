package ai.embernet.halyard

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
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

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FilesScreen(m: Model) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    LaunchedEffect(Unit) { m.hearthStatus() }
    val st = m.hearth
    var spaces by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var space by remember { mutableStateOf<JSONObject?>(null) }
    var files by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var busy by remember { mutableStateOf(false) }
    var url by remember { mutableStateOf("") }
    var token by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    val connected = st?.optBoolean("connected") == true

    LaunchedEffect(connected) {
        if (connected) try {
            spaces = Api.getArr("/api/hearth/tree").objects()
            if (space == null) space = spaces.firstOrNull()
        } catch (e: Exception) { error = e.message ?: "" }
    }
    LaunchedEffect(space) {
        val s = space ?: return@LaunchedEffect
        busy = true
        try { files = Api.getArr("/api/hearth/files", "space" to s.optString("id")).objects() } catch (e: Exception) { error = e.message ?: "" }
        busy = false
    }
    val upload = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { u ->
        val s = space
        if (u != null && s != null) scope.launch {
            try {
                val b = ctx.contentResolver.openInputStream(u)!!.use { it.readBytes() }
                val name = m.uriName(ctx, u)
                Api.postBytes("/api/hearth/upload", b, "space" to s.optString("id"), "title" to name.removeSuffix(".pdf"), "name" to name)
                files = Api.getArr("/api/hearth/files", "space" to s.optString("id")).objects()
                m.say(t("Saved to Hearth Files"))
            } catch (e: Exception) { m.say(e.message ?: "error") }
        }
    }

    Scaffold(topBar = {
        TopAppBar(title = { Text(t("Files")) }, navigationIcon = { IconButton({ m.sub = Sub.None }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, t("Back")) } }, actions = {
            if (connected) {
                IconButton({ upload.launch(arrayOf("application/pdf")) }) { Icon(Icons.Filled.Upload, t("Upload")) }
                IconButton({ scope.launch { try { Api.post("/api/hearth/disconnect"); m.hearthStatus(); spaces = emptyList(); files = emptyList(); space = null } catch (_: Exception) {} } }) { Icon(Icons.Filled.LinkOff, t("Disconnect")) }
            }
        })
    }) { pad ->
        if (st == null) Box(Modifier.padding(pad).fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        else if (!connected) Column(Modifier.padding(pad).padding(24.dp).widthIn(max = 520.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(t("Your Hearth files, by department and folder, with who wrote them."))
            OutlinedTextField(url, { url = it }, Modifier.fillMaxWidth(), label = { Text(t("Hearth address")) }, singleLine = true, placeholder = { Text("https://hearth.example.com") })
            // Staff sign in with Vord, the same sign-in every other app uses; the session is kept by the core, so an update never drops it.
            Button({
                scope.launch {
                    busy = true; error = ""
                    try {
                        val r = Api.post("/api/hearth/vord/start", JSONObject().put("url", url.trim()))
                        if (r.optString("opened") != "yes") ctx.startActivity(android.content.Intent(android.content.Intent.ACTION_VIEW, android.net.Uri.parse(r.optString("url"))).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
                        m.say(t("Finish signing in in your browser, then come back here."))
                        Api.getObj("/api/hearth/vord/wait", "id" to r.optString("id"), timeoutMs = 600_000)
                        m.hearthStatus()
                    } catch (e: Exception) { error = e.message ?: "error" }
                    busy = false
                }
            }, Modifier.fillMaxWidth(), enabled = url.isNotBlank() && !busy) { Text(t("Sign in with Vord")) }
            var tokenOpen by remember { mutableStateOf(false) }
            TextButton({ tokenOpen = !tokenOpen }) { Text(t("Use a Hearth token instead")) }
            if (tokenOpen) {
                OutlinedTextField(token, { token = it }, Modifier.fillMaxWidth(), label = { Text(t("App password")) }, singleLine = true, visualTransformation = PasswordVisualTransformation())
                Button({
                    scope.launch {
                        busy = true; error = ""
                        try { Api.post("/api/hearth/connect", JSONObject().put("url", url.trim()).put("token", token.trim())); m.hearthStatus() } catch (e: Exception) { error = e.message ?: "error" }
                        busy = false
                    }
                }, Modifier.fillMaxWidth(), enabled = url.isNotBlank() && token.isNotBlank() && !busy) { Text(t("Connect")) }
            }
            if (error.isNotEmpty()) Text(error, color = MaterialTheme.colorScheme.error)
        } else Column(Modifier.padding(pad).fillMaxSize()) {
            var menu by remember { mutableStateOf(false) }
            Box {
                TextButton({ menu = true }, Modifier.padding(horizontal = 8.dp)) { Icon(Icons.Filled.Folder, null); Spacer(Modifier.width(8.dp)); Text(space?.optString("path")?.ifEmpty { space?.optString("name") } ?: t("Choose a folder")) }
                DropdownMenu(menu, { menu = false }) {
                    spaces.forEach { s -> DropdownMenuItem({ Text("  ".repeat(s.optInt("depth")) + s.optString("name") + " (${s.optInt("documents")})") }, { space = s; menu = false }) }
                }
            }
            if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
            LazyColumn(Modifier.fillMaxSize()) {
                items(files, key = { it.optString("id") }) { f ->
                    val pdf = f.optString("kind") == "pdf"
                    ListItem(
                        headlineContent = { Text(f.optString("title"), maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        supportingContent = { Text(listOf(f.optString("author"), sizeText(f.optLong("size")), f.optString("updated_at").take(10)).filter { it.isNotEmpty() }.joinToString("  ")) },
                        leadingContent = { Icon(when (f.optString("kind")) { "pdf" -> Icons.Filled.PictureAsPdf; "sheet" -> Icons.Filled.TableChart; "deck" -> Icons.Filled.Slideshow; else -> Icons.Filled.Description }, null) },
                        trailingContent = { if (pdf) IconButton({
                            scope.launch { try {
                                val b = Api.bytes("/api/hearth/file", "id" to f.optString("id"), "name" to f.optString("title") + ".pdf")
                                m.compose(Draft().also { it.files.add(Api.Part(f.optString("title") + ".pdf", "application/pdf", b)) })
                            } catch (e: Exception) { m.say(e.message ?: "error") } }
                        }) { Icon(Icons.Filled.AttachFile, t("Attach")) } },
                        modifier = Modifier.clickable(enabled = pdf) {
                            scope.launch {
                                try {
                                    val b = Api.bytes("/api/hearth/file", "id" to f.optString("id"), "name" to f.optString("title") + ".pdf")
                                    m.pdf = PdfDoc(f.optString("title") + ".pdf", b, null, space?.optString("id") ?: "")
                                } catch (e: Exception) { m.say(e.message ?: "error") }
                            }
                        },
                    )
                    HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                }
            }
        }
    }
}
