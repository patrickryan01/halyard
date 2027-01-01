package ai.embernet.halyard

import android.content.Intent
import android.webkit.MimeTypeMap
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.InsertDriveFile
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.File

/**
 * Files on this phone: the same folders, listing and changes the desktop has, kept by the same core, in a folder of Halyard's own on the phone
 * (Android gives an app no other folder without a picker). Files come in through Android's document picker and go out through it, and a file opens
 * in whichever app the phone offers for it. With Hearth connected, Hearth's files are one tap away and everything works on both.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FilesHome(m: Model) {
    var hearth by remember { mutableStateOf(false) }
    if (hearth) { BackHandler { hearth = false }; FilesScreen(m); return }
    LocalFilesScreen(m) { hearth = true }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun LocalFilesScreen(m: Model, onHearth: () -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var root by remember { mutableStateOf("") }
    var dir by remember { mutableStateOf("") }
    var entries by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var error by remember { mutableStateOf("") }
    var newFolder by remember { mutableStateOf(false) }
    var acting by remember { mutableStateOf<JSONObject?>(null) }
    var exporting by remember { mutableStateOf<JSONObject?>(null) }

    fun join(a: String, b: String) = if (a.isEmpty()) b else "$a/$b"
    fun load() = scope.launch {
        try {
            if (root.isEmpty()) {
                val home = File(ctx.filesDir, "Files").apply { mkdirs() }
                root = Api.post("/api/files/roots/add", JSONObject().put("Path", home.absolutePath)).optString("id")
            }
            entries = Api.getArr("/api/files/list", "root" to root, "path" to dir).objects().sortedWith(compareByDescending<JSONObject> { it.optBoolean("dir") }.thenBy { it.str("name").lowercase() })
            error = ""
        } catch (e: Exception) { error = e.message ?: "error" }
    }
    LaunchedEffect(dir) { load() }
    BackHandler(enabled = dir.isNotEmpty()) { dir = dir.substringBeforeLast('/', "") }

    val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        if (uris.isNotEmpty()) scope.launch {
            try {
                for (u in uris) {
                    val b = ctx.contentResolver.openInputStream(u)!!.use { it.readBytes() }
                    Api.postBytes("/api/files/write", b, "root" to root, "path" to join(dir, m.uriName(ctx, u)))
                }
                load()
            } catch (e: Exception) { m.say(e.message ?: "error") }
        }
    }
    val save = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/octet-stream")) { u ->
        val e = exporting; exporting = null
        if (u != null && e != null) scope.launch {
            try {
                val b = Api.bytes("/api/files/read", "root" to root, "path" to join(dir, e.str("name")))
                ctx.contentResolver.openOutputStream(u)!!.use { it.write(b) }
                m.say(t("Saved"))
            } catch (x: Exception) { m.say(x.message ?: "error") }
        }
    }

    Scaffold(topBar = {
        TopAppBar(
            title = { Column { Text(t("Files")); Text(t("On this phone") + if (dir.isEmpty()) "" else " / $dir", style = MaterialTheme.typography.labelSmall) } },
            navigationIcon = { IconButton({ if (dir.isNotEmpty()) dir = dir.substringBeforeLast('/', "") else m.sub = Sub.None }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, t("Back")) } },
            actions = {
                IconButton({ pick.launch("*/*") }) { Icon(Icons.Filled.Upload, t("Add files")) }
                IconButton({ newFolder = true }) { Icon(Icons.Filled.CreateNewFolder, t("New folder")) }
                TextButton(onHearth) { Text(t("Hearth files")) }
            })
    }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            if (error.isNotEmpty()) Text(error, Modifier.padding(16.dp), color = MaterialTheme.colorScheme.error)
            if (entries.isEmpty() && error.isEmpty()) Text(t("Nothing here yet. Add files, or make a folder."), Modifier.padding(16.dp))
            LazyColumn(Modifier.fillMaxSize()) {
                items(entries, key = { it.str("name") }) { e ->
                    val d = e.optBoolean("dir")
                    ListItem(
                        headlineContent = { Text(e.str("name")) },
                        supportingContent = { if (!d) Text(localSizeText(e.optLong("size"))) },
                        leadingContent = { Icon(if (d) Icons.Filled.Folder else Icons.AutoMirrored.Filled.InsertDriveFile, null) },
                        trailingContent = { IconButton({ acting = e }) { Icon(Icons.Filled.MoreVert, t("More")) } },
                        modifier = Modifier.clickable {
                            if (d) dir = join(dir, e.str("name")) else scope.launch {
                                try {
                                    val name = e.str("name")
                                    val b = Api.bytes("/api/files/read", "root" to root, "path" to join(dir, name))
                                    val f = File(File(ctx.cacheDir, "share").apply { mkdirs() }, name).apply { writeBytes(b) }
                                    val mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(f.extension.lowercase()) ?: "*/*"
                                    ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_VIEW).setDataAndType(FileProvider.getUriForFile(ctx, ctx.packageName + ".files", f), mime)
                                        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION), name))
                                } catch (x: Exception) { m.say(x.message ?: "error") }
                            }
                        })
                }
            }
        }
    }

    if (newFolder) {
        var name by remember { mutableStateOf("") }
        AlertDialog({ newFolder = false }, title = { Text(t("New folder")) }, text = { OutlinedTextField(name, { name = it }, singleLine = true, label = { Text(t("Name")) }) },
            confirmButton = { TextButton({ scope.launch { try { Api.post("/api/files/mkdir", JSONObject().put("root", root).put("path", dir).put("name", name.trim())); newFolder = false; load() } catch (x: Exception) { m.say(x.message ?: "error") } } }, enabled = name.isNotBlank()) { Text(t("Make")) } },
            dismissButton = { TextButton({ newFolder = false }) { Text(t("Cancel")) } })
    }
    acting?.let { e ->
        var rename by remember(e) { mutableStateOf(false) }
        var name by remember(e) { mutableStateOf(e.str("name")) }
        if (rename) AlertDialog({ acting = null }, title = { Text(t("Rename")) }, text = { OutlinedTextField(name, { name = it }, singleLine = true) },
            confirmButton = { TextButton({ scope.launch { try { Api.post("/api/files/rename", JSONObject().put("root", root).put("path", join(dir, e.str("name"))).put("name", name.trim())); acting = null; load() } catch (x: Exception) { acting = null; m.say(x.message ?: "error") } } }) { Text(t("Rename")) } },
            dismissButton = { TextButton({ acting = null }) { Text(t("Cancel")) } })
        else AlertDialog({ acting = null }, title = { Text(e.str("name")) }, text = {
            Column {
                TextButton({ rename = true }) { Text(t("Rename")) }
                if (!e.optBoolean("dir")) TextButton({ exporting = e; acting = null; save.launch(e.str("name")) }) { Text(t("Save a copy to your phone")) }
                TextButton({ scope.launch { try { Api.post("/api/files/trash", JSONObject().put("root", root).put("path", join(dir, e.str("name")))); acting = null; load() } catch (x: Exception) { acting = null; m.say(x.message ?: "error") } } }) { Text(t("Remove")) }
            }
        }, confirmButton = {}, dismissButton = { TextButton({ acting = null }) { Text(t("Cancel")) } })
    }
}

private fun localSizeText(n: Long) = when {
    n < 1024 -> "$n B"
    n < 1024 * 1024 -> "${n / 1024} KB"
    else -> String.format("%.1f MB", n / 1048576.0)
}
