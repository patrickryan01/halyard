package ai.embernet.pdftools

import android.Manifest
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageCapture
import androidx.camera.core.ImageCaptureException
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream

private class ScanPage(val raw: Bitmap, var corners: List<Pair<Float, Float>>, var look: ScanLook = ScanLook.Color) {
    var done by mutableStateOf<Bitmap?>(null)
}

private fun rotate(b: Bitmap, deg: Float): Bitmap = Bitmap.createBitmap(b, 0, 0, b.width, b.height, Matrix().apply { postRotate(deg) }, true)

private fun downscale(b: Bitmap, max: Int = 2600): Bitmap {
    val s = max.toFloat() / maxOf(b.width, b.height)
    return if (s >= 1f) b else Bitmap.createScaledBitmap(b, (b.width * s).toInt(), (b.height * s).toInt(), true)
}

/** What the app does with the finished scan, such as Attach to the message or Open to sign it. The scan is cleared after it runs. */
class ScanAction(val label: String, val run: (name: String, pdf: ByteArray) -> Unit)

/** Camera, edge detection, flattening and clean up, many pages, then one PDF handed to the app. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ScanPages(actions: List<ScanAction>, onMessage: (String) -> Unit, onBack: (() -> Unit)? = null) {
    val accent = MaterialTheme.colorScheme.primary
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val pages = remember { mutableStateListOf<ScanPage>() }
    var current by remember { mutableIntStateOf(-1) }       // -1 is the camera
    var look by remember { mutableStateOf(ScanLook.Color) }
    var hasCam by remember { mutableStateOf(ContextCompat.checkSelfPermission(ctx, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) }
    var busy by remember { mutableStateOf(false) }
    val askCam = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { hasCam = it }
    val capture = remember { ImageCapture.Builder().setCaptureMode(ImageCapture.CAPTURE_MODE_MAXIMIZE_QUALITY).build() }

    suspend fun addPage(b: Bitmap) {
        val src = withContext(Dispatchers.Default) { downscale(b) }
        val corners = withContext(Dispatchers.Default) { Scanner.detect(src) }
        val p = ScanPage(src, corners, look)
        p.done = withContext(Dispatchers.Default) { Scanner.flatten(src, corners, look) }
        pages.add(p); current = pages.lastIndex
    }

    val gallery = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { us ->
        scope.launch {
            busy = true
            for (u in us) withContext(Dispatchers.IO) { ctx.contentResolver.openInputStream(u)?.use { BitmapFactory.decodeStream(it) } }?.let { addPage(it) }
            busy = false
        }
    }

    fun redo(p: ScanPage) = scope.launch { busy = true; p.done = withContext(Dispatchers.Default) { Scanner.flatten(p.raw, p.corners, p.look) }; busy = false }

    suspend fun makePdf(): ByteArray = withContext(Dispatchers.Default) {
        PdfTools.writer.fromImages(pages.map { p ->
            val out = ByteArrayOutputStream()
            (p.done ?: p.raw).compress(Bitmap.CompressFormat.JPEG, 82, out)
            out.toByteArray()
        })
    }

    Scaffold(topBar = {
        TopAppBar(title = { Text(t("Scan")) }, navigationIcon = { if (onBack != null) IconButton(onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, t("Back")) } }, actions = {
            if (pages.isNotEmpty()) actions.forEach { ac ->
                TextButton({ scope.launch { busy = true; try { val pdf = makePdf(); ac.run(scanName(), pdf); pages.clear(); current = -1 } catch (e: Exception) { onMessage(e.message ?: "error") }; busy = false } }) { Text(ac.label) }
            }
        })
    }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            Box(Modifier.weight(1f).fillMaxWidth().background(Color.Black)) {
                if (current < 0) {
                    if (!hasCam) Column(Modifier.align(Alignment.Center).padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                        Text(t("Halyard uses the camera only to scan pages you choose."), color = Color.White)
                        Button({ askCam.launch(Manifest.permission.CAMERA) }) { Text(t("Allow the camera")) }
                    } else CameraPreview(capture)
                } else {
                    val p = pages[current]
                    CropEditor(p, onChange = { redo(p) })
                }
                if (busy) LinearProgressIndicator(Modifier.align(Alignment.TopCenter).fillMaxWidth())
            }
            if (current >= 0) {
                val p = pages[current]
                Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp), horizontalArrangement = Arrangement.SpaceEvenly, verticalAlignment = Alignment.CenterVertically) {
                    SingleChoiceSegmentedButtonRow {
                        ScanLook.entries.forEachIndexed { i, l ->
                            SegmentedButton(p.look == l, { p.look = l; look = l; redo(p) }, SegmentedButtonDefaults.itemShape(i, 3)) {
                                Text(when (l) { ScanLook.Color -> t("Color"); ScanLook.Gray -> t("Gray"); else -> t("Black and white") }, maxLines = 1, fontSize = 11.sp)
                            }
                        }
                    }
                    IconButton({
                        scope.launch { busy = true; val r = withContext(Dispatchers.Default) { rotate(p.raw, 90f) }; val np = ScanPage(r, Scanner.detect(r), p.look); pages[current] = np; redo(np); busy = false }
                    }) { Icon(Icons.Filled.RotateRight, t("Rotate")) }
                    IconButton({ pages.removeAt(current); current = pages.lastIndex }) { Icon(Icons.Filled.Delete, t("Delete")) }
                }
            }
            LazyRow(Modifier.fillMaxWidth().height(84.dp).padding(8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                itemsIndexed(pages) { i, p ->
                    Image((p.done ?: p.raw).asImageBitmap(), "${t("Page")} ${i + 1}", Modifier.height(68.dp).widthIn(max = 56.dp)
                        .background(if (i == current) accent else Color.White).padding(2.dp)
                        .clickable { current = i }, contentScale = androidx.compose.ui.layout.ContentScale.Fit)
                }
            }
            Row(Modifier.fillMaxWidth().padding(12.dp), horizontalArrangement = Arrangement.SpaceEvenly, verticalAlignment = Alignment.CenterVertically) {
                IconButton({ gallery.launch("image/*") }) { Icon(Icons.Filled.PhotoLibrary, t("From photos")) }
                FilledIconButton({
                    if (current >= 0) current = -1
                    else if (hasCam) capture.takePicture(ContextCompat.getMainExecutor(ctx), object : ImageCapture.OnImageCapturedCallback() {
                        override fun onCaptureSuccess(image: ImageProxy) {
                            val bmp = image.toBitmap().let { b -> if (image.imageInfo.rotationDegrees != 0) rotate(b, image.imageInfo.rotationDegrees.toFloat()) else b }
                            image.close()
                            scope.launch { busy = true; addPage(bmp); busy = false }
                        }
                        override fun onError(e: ImageCaptureException) { onMessage(e.message ?: "error") }
                    })
                }, Modifier.size(64.dp)) { Icon(if (current >= 0) Icons.Filled.Add else Icons.Filled.PhotoCamera, t("Capture"), Modifier.size(32.dp)) }
                Text("${pages.size}", style = MaterialTheme.typography.titleMedium)
            }
        }
    }
}

private fun scanName() = "Scan " + java.text.SimpleDateFormat("yyyy-MM-dd HH.mm", java.util.Locale.US).format(java.util.Date()) + ".pdf"

@Composable
private fun CameraPreview(capture: ImageCapture) {
    val ctx = LocalContext.current
    val owner = LocalLifecycleOwner.current
    AndroidView(factory = { c ->
        val v = PreviewView(c).apply { scaleType = PreviewView.ScaleType.FIT_CENTER }
        val f = ProcessCameraProvider.getInstance(c)
        f.addListener({
            val prov = f.get()
            val pv = Preview.Builder().build().also { it.surfaceProvider = v.surfaceProvider }
            try { prov.unbindAll(); prov.bindToLifecycle(owner, CameraSelector.DEFAULT_BACK_CAMERA, pv, capture) } catch (_: Exception) {}
        }, ContextCompat.getMainExecutor(ctx))
        v
    }, Modifier.fillMaxSize())
}

/** The page as flattened, with the detected corners shown on the original so they can be moved. */
@Composable
private fun CropEditor(p: ScanPage, onChange: () -> Unit) {
    val accent = MaterialTheme.colorScheme.primary
    var showRaw by remember(p) { mutableStateOf(false) }
    var size by remember { mutableStateOf(androidx.compose.ui.unit.IntSize.Zero) }
    var corners by remember(p) { mutableStateOf(p.corners) }
    Box(Modifier.fillMaxSize().onSizeChanged { size = it }) {
        val bmp = if (showRaw) p.raw else (p.done ?: p.raw)
        Image(bmp.asImageBitmap(), null, Modifier.fillMaxSize(), contentScale = androidx.compose.ui.layout.ContentScale.Fit)
        if (showRaw && size.width > 0) {
            // the picture is fitted in the box: work out where it sits
            val s = minOf(size.width.toFloat() / p.raw.width, size.height.toFloat() / p.raw.height)
            val iw = p.raw.width * s; val ih = p.raw.height * s
            val ox = (size.width - iw) / 2; val oy = (size.height - ih) / 2
            Canvas(Modifier.fillMaxSize().pointerInput(p) {
                var grab = -1
                detectDragGestures(
                    onDragStart = { o -> grab = corners.indices.minBy { i -> (Offset(ox + corners[i].first * iw, oy + corners[i].second * ih) - o).getDistance() }
                        .takeIf { i -> (Offset(ox + corners[i].first * iw, oy + corners[i].second * ih) - o).getDistance() < 90f } ?: -1 },
                    onDragEnd = { if (grab >= 0) { p.corners = corners; onChange() }; grab = -1 },
                ) { c, d ->
                    if (grab >= 0) { c.consume(); corners = corners.toMutableList().also { l -> l[grab] = ((l[grab].first + d.x / iw).coerceIn(0f, 1f)) to ((l[grab].second + d.y / ih).coerceIn(0f, 1f)) } }
                }
            }) {
                val pts = corners.map { Offset(ox + it.first * iw, oy + it.second * ih) }
                val path = Path().apply { moveTo(pts[0].x, pts[0].y); pts.drop(1).forEach { lineTo(it.x, it.y) }; close() }
                drawPath(path, accent, style = Stroke(4f))
                pts.forEach { drawCircle(accent, 18f, it); drawCircle(Color.White, 8f, it) }
            }
        }
        FilterChip(showRaw, { showRaw = !showRaw }, label = { Text(if (showRaw) t("Done") else t("Adjust edges")) }, modifier = Modifier.align(Alignment.TopEnd).padding(8.dp))
    }
}
