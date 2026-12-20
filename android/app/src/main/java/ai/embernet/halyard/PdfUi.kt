package ai.embernet.halyard

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Path
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Canvas as DrawCanvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import kotlin.math.roundToInt

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PdfHome(m: Model) {
    val ctx = LocalContext.current
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { u -> if (u != null) m.openPdfUri(ctx, u) }
    Scaffold(topBar = { TopAppBar(title = { Text("PDF") }) }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize().padding(24.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(t("Read, sign and send PDFs, and scan paper into one."), color = MaterialTheme.colorScheme.onSurfaceVariant)
            Button({ pick.launch(arrayOf("application/pdf")) }, Modifier.fillMaxWidth()) { Icon(Icons.Filled.FolderOpen, null); Spacer(Modifier.width(8.dp)); Text(t("Open a PDF")) }
            OutlinedButton({ m.tab = Section.Files }, Modifier.fillMaxWidth()) { Icon(Icons.Filled.Folder, null); Spacer(Modifier.width(8.dp)); Text(t("Open from Files")) }
            OutlinedButton({ m.tab = Section.Scan }, Modifier.fillMaxWidth()) { Icon(Icons.Filled.DocumentScanner, null); Spacer(Modifier.width(8.dp)); Text(t("Scan a document")) }
            Text(t("PDFs in your mail open here from the attachment."), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

/** A picture the person is about to place on a page. */
private class Pending(val png: ByteArray, val bmp: Bitmap) {
    var x by mutableFloatStateOf(0.2f)
    var y by mutableFloatStateOf(0.6f)
    var w by mutableFloatStateOf(0.35f)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PdfScreen(m: Model, doc: PdfDoc) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var rev by remember { mutableIntStateOf(0) }
    var pages by remember { mutableStateOf<PdfPages?>(null) }
    var zoom by remember { mutableFloatStateOf(1f) }
    var signSheet by remember { mutableStateOf(false) }
    var textDialog by remember { mutableStateOf(false) }
    var pending by remember { mutableStateOf<Pending?>(null) }
    var menu by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    val list = rememberLazyListState()
    BackHandler { if (pending != null) pending = null else m.pdf = null }

    LaunchedEffect(rev) {
        val old = pages
        pages = withContext(Dispatchers.IO) { try { PdfPages(ctx, doc.bytes) } catch (e: Exception) { null } }
        old?.close()
        if (pages == null) m.say(t("That file could not be opened"))
    }
    DisposableEffect(Unit) { onDispose { pages?.close() } }

    val save = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/pdf")) { u ->
        if (u != null) scope.launch(Dispatchers.IO) { ctx.contentResolver.openOutputStream(u)?.use { it.write(doc.bytes) }; m.say(t("Saved")) }
    }

    fun place() {
        val p = pending ?: return
        val page = list.firstVisibleItemIndex
        busy = true
        scope.launch {
            try {
                val aspect = p.bmp.height.toDouble() / p.bmp.width
                val pg = pages!!.size(page)
                val h = p.w * aspect * pg.first / pg.second
                doc.bytes = withContext(Dispatchers.IO) { stamp(doc.bytes, page, p.png, p.x.toDouble(), p.y.toDouble(), p.w.toDouble(), h) }
                pending = null; rev++
            } catch (e: Exception) { m.say(e.message ?: "error") }
            busy = false
        }
    }

    fun startPlacing(bmp: Bitmap) { pending = Pending(bmp.png(), bmp) }

    Scaffold(topBar = {
        TopAppBar(title = { Text(doc.name, maxLines = 1) },
            navigationIcon = { IconButton({ m.pdf = null }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, t("Back")) } },
            actions = {
                if (pending == null) {
                    IconButton({ signSheet = true }) { Icon(Icons.Filled.Draw, t("Sign")) }
                    IconButton({ textDialog = true }) { Icon(Icons.Filled.TextFields, t("Add text")) }
                    IconButton({ zoom = (zoom * 1.25f).coerceAtMost(4f) }) { Icon(Icons.Filled.ZoomIn, t("Zoom in")) }
                    IconButton({ zoom = (zoom / 1.25f).coerceAtLeast(1f) }) { Icon(Icons.Filled.ZoomOut, t("Zoom out")) }
                    Box {
                        IconButton({ menu = true }) { Icon(Icons.Filled.MoreVert, null) }
                        DropdownMenu(menu, { menu = false }) {
                            val rt = doc.replyTo
                            if (rt != null) DropdownMenuItem({ Text(t("Reply with this PDF")) }, { menu = false; m.replyTo(rt, false); m.draft?.files?.add(Api.Part(signedName(doc.name), "application/pdf", doc.bytes)); m.pdf = null })
                            DropdownMenuItem({ Text(t("Send in a new message")) }, { menu = false; m.compose(Draft().also { it.files.add(Api.Part(signedName(doc.name), "application/pdf", doc.bytes)) }); m.pdf = null })
                            DropdownMenuItem({ Text(t("Save to this device")) }, { menu = false; save.launch(signedName(doc.name)) })
                            DropdownMenuItem({ Text(t("Share")) }, { menu = false; shareBytes(ctx, signedName(doc.name), "application/pdf", doc.bytes) })
                            DropdownMenuItem({ Text(t("Save to Hearth Files")) }, { menu = false; m.saveToHearth(doc) })
                        }
                    }
                } else {
                    TextButton({ pending = null }) { Text(t("Cancel")) }
                    Button({ place() }, enabled = !busy) { Text(t("Place")) }
                }
            })
    }) { pad ->
        val pg = pages
        if (pg == null) Box(Modifier.padding(pad).fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        else BoxWithConstraints(Modifier.padding(pad).fillMaxSize().background(MaterialTheme.colorScheme.surfaceVariant)) {
            val widthDp = maxWidth * zoom
            val density = LocalDensity.current
            val px = with(density) { (maxWidth * zoom).roundToPx() }
            Box(Modifier.fillMaxSize().horizontalScroll(rememberScrollState()).pointerInput(Unit) {
                detectTransformGestures { _, _, g, _ -> zoom = (zoom * g).coerceIn(1f, 4f) }
            }) {
                LazyColumn(Modifier.width(widthDp), state = list, verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(vertical = 8.dp)) {
                    itemsIndexed((0 until pg.count).toList()) { i, _ ->
                        var img by remember(rev, px) { mutableStateOf<ImageBitmap?>(null) }
                        LaunchedEffect(rev, px) { img = withContext(Dispatchers.IO) { try { pg.render(i, px).asImageBitmap() } catch (_: Exception) { null } } }
                        Box(Modifier.fillMaxWidth().background(Color.White)) {
                            val b = img
                            if (b != null) Image(b, "${t("Page")} ${i + 1}", Modifier.fillMaxWidth()) else Box(Modifier.fillMaxWidth().height(400.dp))
                            val p = pending
                            if (p != null && i == list.firstVisibleItemIndex) PlaceOverlay(p)
                        }
                    }
                }
            }
            if (pending != null) {
                val p = pending!!
                Surface(Modifier.align(Alignment.BottomCenter).padding(12.dp), shape = MaterialTheme.shapes.large, tonalElevation = 6.dp) {
                    Row(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text(t("Size")); Spacer(Modifier.width(8.dp))
                        Slider(p.w, { p.w = it; p.x = p.x.coerceAtMost(1f - it) }, valueRange = 0.08f..0.9f, modifier = Modifier.width(220.dp))
                    }
                }
            }
        }
    }
    if (signSheet) SignatureSheet(onDismiss = { signSheet = false }, onPick = { signSheet = false; startPlacing(it) })
    if (textDialog) TextStampDialog(onDismiss = { textDialog = false }, onPick = { textDialog = false; startPlacing(it) })
}

fun signedName(n: String): String {
    val base = n.removeSuffix(".pdf").removeSuffix(".PDF")
    return if (base.endsWith("-signed")) "$base.pdf" else "$base-signed.pdf"
}

/** The picture being placed, drawn over the page where the person drags it. */
@Composable
private fun BoxScope.PlaceOverlay(p: Pending) {
    var size by remember { mutableStateOf(androidx.compose.ui.unit.IntSize.Zero) }
    val dens = LocalDensity.current
    Box(Modifier.matchParentSize().onSizeChanged { size = it }) {
        if (size.width > 0) {
            val wPx = p.w * size.width
            val hPx = wPx * p.bmp.height / p.bmp.width
            Image(p.bmp.asImageBitmap(), null, Modifier
                .offset { IntOffset((p.x * size.width).roundToInt(), (p.y * size.height).roundToInt()) }
                .size(with(dens) { wPx.toDp() }, with(dens) { hPx.toDp() })
                .border(1.dp, Teal)
                .pointerInput(size) {
                    detectDragGestures { c, d ->
                        c.consume()
                        p.x = (p.x + d.x / size.width).coerceIn(0f, 1f - p.w)
                        p.y = (p.y + d.y / size.height).coerceIn(0f, 0.98f)
                    }
                })
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SignatureSheet(onDismiss: () -> Unit, onPick: (Bitmap) -> Unit) {
    val ctx = LocalContext.current
    val saved = remember { File(ctx.filesDir, "signature.png") }
    var mode by remember { mutableIntStateOf(if (saved.exists()) 2 else 0) }
    var typed by remember { mutableStateOf("") }
    val strokes = remember { mutableStateListOf<List<Offset>>() }
    var keep by remember { mutableStateOf(true) }
    var canvasSize by remember { mutableStateOf(androidx.compose.ui.unit.IntSize(1, 1)) }
    ModalBottomSheet(onDismiss) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            SecondaryTabRow(mode) {
                listOf(t("Draw"), t("Type"), t("Saved")).forEachIndexed { i, s -> Tab(mode == i, { mode = i }, text = { Text(s) }, enabled = i != 2 || saved.exists()) }
            }
            when (mode) {
                0 -> {
                    Box(Modifier.fillMaxWidth().height(180.dp).background(Color.White).border(1.dp, MaterialTheme.colorScheme.outline).onSizeChanged { canvasSize = it }
                        .pointerInput(Unit) {
                            detectDragGestures(onDragStart = { strokes.add(listOf(it)) }) { c, _ ->
                                c.consume(); strokes[strokes.lastIndex] = strokes.last() + c.position
                            }
                        }) {
                        DrawCanvas(Modifier.fillMaxSize()) {
                            strokes.forEach { s ->
                                val path = androidx.compose.ui.graphics.Path()
                                s.forEachIndexed { i, o -> if (i == 0) path.moveTo(o.x, o.y) else path.lineTo(o.x, o.y) }
                                drawPath(path, Color(0xFF101828), style = Stroke(5f, cap = androidx.compose.ui.graphics.StrokeCap.Round, join = androidx.compose.ui.graphics.StrokeJoin.Round))
                            }
                        }
                        if (strokes.isEmpty()) Text(t("Sign here"), Modifier.align(Alignment.Center), color = Color.LightGray, fontSize = 20.sp)
                    }
                    TextButton({ strokes.clear() }) { Text(t("Clear")) }
                }
                1 -> OutlinedTextField(typed, { typed = it }, Modifier.fillMaxWidth(), label = { Text(t("Your name")) }, singleLine = true)
                else -> if (saved.exists()) Image(android.graphics.BitmapFactory.decodeFile(saved.path).asImageBitmap(), null, Modifier.fillMaxWidth().height(120.dp).background(Color.White))
            }
            if (mode != 2) Row(verticalAlignment = Alignment.CenterVertically) { Checkbox(keep, { keep = it }); Text(t("Keep this signature for next time")) }
            Button({
                val bmp: Bitmap? = when (mode) {
                    0 -> if (strokes.isEmpty()) null else drawnBitmap(strokes, canvasSize)
                    1 -> if (typed.isBlank()) null else textPicture(typed.trim(), true)
                    else -> android.graphics.BitmapFactory.decodeFile(saved.path)
                }
                if (bmp != null) {
                    if (mode != 2 && keep) saved.writeBytes(bmp.png())
                    onPick(bmp)
                }
            }, Modifier.fillMaxWidth().padding(bottom = 16.dp)) { Text(t("Use this signature")) }
        }
    }
}

/** The drawn strokes cropped to their own bounds, transparent behind. */
private fun drawnBitmap(strokes: List<List<Offset>>, size: androidx.compose.ui.unit.IntSize): Bitmap {
    val pts = strokes.flatten()
    val pad = 12f
    val minX = pts.minOf { it.x } - pad; val minY = pts.minOf { it.y } - pad
    val w = (pts.maxOf { it.x } - minX + pad).toInt().coerceAtLeast(40); val h = (pts.maxOf { it.y } - minY + pad).toInt().coerceAtLeast(40)
    val b = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
    val c = Canvas(b)
    val p = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = 0xFF101828.toInt(); style = Paint.Style.STROKE; strokeWidth = 5f; strokeCap = Paint.Cap.ROUND; strokeJoin = Paint.Join.ROUND }
    for (s in strokes) {
        val path = Path()
        s.forEachIndexed { i, o -> if (i == 0) path.moveTo(o.x - minX, o.y - minY) else path.lineTo(o.x - minX, o.y - minY) }
        if (s.size == 1) c.drawPoint(s[0].x - minX, s[0].y - minY, p) else c.drawPath(path, p)
    }
    return b
}

@Composable
fun TextStampDialog(onDismiss: () -> Unit, onPick: (Bitmap) -> Unit) {
    var s by remember { mutableStateOf("") }
    AlertDialog(onDismissRequest = onDismiss, title = { Text(t("Add text")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(s, { s = it }, Modifier.fillMaxWidth(), label = { Text(t("Text, initials or a date")) })
                TextButton({ s = java.text.DateFormat.getDateInstance(java.text.DateFormat.MEDIUM).format(java.util.Date()) }) { Text(t("Today's date")) }
            }
        },
        confirmButton = { TextButton({ if (s.isNotBlank()) onPick(textPicture(s.trim(), false)) }) { Text(t("Next")) } },
        dismissButton = { TextButton(onDismiss) { Text(t("Cancel")) } })
}

fun Model.saveToHearth(doc: PdfDoc) {
    viewModelScope.launch {
        try {
            val sp = doc.hearthSpace.ifEmpty { Api.getArr("/api/hearth/tree").objects().firstOrNull()?.optString("id") ?: "" }
            Api.postBytes("/api/hearth/upload", doc.bytes, "space" to sp, "title" to doc.name.removeSuffix(".pdf"), "name" to signedName(doc.name))
            say(t("Saved to Hearth Files"))
        } catch (e: Exception) { say(e.message ?: t("Connect Hearth Files first")) }
    }
}
