package ai.embernet.halyard

import android.content.Context
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DocumentScanner
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewModelScope
import ai.embernet.mobile.Mobile
import ai.embernet.pdftools.PdfAction
import ai.embernet.pdftools.PdfTools
import ai.embernet.pdftools.PdfViewer
import ai.embernet.pdftools.PdfWriter
import ai.embernet.pdftools.ScanAction
import ai.embernet.pdftools.ScanPages
import ai.embernet.pdftools.signedName
import kotlinx.coroutines.launch

/** A PDF held on the phone: where it came from, and the message to reply to with the signed copy. */
class PdfDoc(val name: String, var bytes: ByteArray, val replyTo: Msg? = null, val hearthSpace: String = "")

/** The shared PDF library writes through the Go pdftools package that is bound into this app's core. */
object GoPdfWriter : PdfWriter {
    override fun stamp(pdf: ByteArray, page: Int, png: ByteArray, x: Double, y: Double, w: Double, h: Double): ByteArray =
        Mobile.signPDF(pdf, page.toLong(), png, x, y, w, h, 0.0)

    override fun fromImages(pages: List<ByteArray>): ByteArray {
        val b = Mobile.newPDFBuilder()
        pages.forEach { b.addPage(it) }
        return b.bytes()
    }
}

fun initPdfTools() { PdfTools.writer = GoPdfWriter; PdfTools.t = { t(it) } }

fun Model.openPdfBytes(ctx: Context, name: String, b: ByteArray, replyTo: Msg? = null) { pdf = PdfDoc(name, b, replyTo) }

fun Model.openPdfUri(ctx: Context, u: Uri) {
    val b = try { ctx.contentResolver.openInputStream(u)?.use { it.readBytes() } } catch (_: Exception) { null } ?: return say(t("That file could not be opened"))
    openPdfBytes(ctx, uriName(ctx, u).ifEmpty { "document.pdf" }, b)
}

fun Model.attachUri(ctx: Context, d: Draft, u: Uri) {
    val b = ctx.contentResolver.openInputStream(u)?.use { it.readBytes() } ?: return
    d.files.add(Api.Part(uriName(ctx, u), ctx.contentResolver.getType(u) ?: "application/octet-stream", b))
}

fun Model.saveToHearth(name: String, bytes: ByteArray, space: String) {
    viewModelScope.launch {
        try {
            val sp = space.ifEmpty { Api.getArr("/api/hearth/tree").objects().firstOrNull()?.optString("id") ?: "" }
            Api.postBytes("/api/hearth/upload", bytes, "space" to sp, "title" to name.removeSuffix(".pdf"), "name" to signedName(name))
            say(t("Saved to Hearth Files"))
        } catch (e: Exception) { say(e.message ?: t("Connect Hearth Files first")) }
    }
}

@Composable
fun PdfScreen(m: Model, doc: PdfDoc) {
    val ctx = LocalContext.current
    val acts = buildList {
        doc.replyTo?.let { rt -> add(PdfAction(t("Reply with this PDF")) { n, b -> m.replyTo(rt, false); m.draft?.files?.add(Api.Part(n, "application/pdf", b)); m.pdf = null }) }
        add(PdfAction(t("Send in a new message")) { n, b -> m.compose(Draft().also { it.files.add(Api.Part(n, "application/pdf", b)) }); m.pdf = null })
        add(PdfAction(t("Share")) { n, b -> shareBytes(ctx, n, "application/pdf", b) })
        add(PdfAction(t("Save to Hearth Files")) { n, b -> m.saveToHearth(n, b, doc.hearthSpace) })
    }
    PdfViewer(doc.name, doc.bytes, acts, onBack = { m.pdf = null }, onMessage = { m.say(it) })
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PdfHome(m: Model) {
    val ctx = LocalContext.current
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { u -> if (u != null) m.openPdfUri(ctx, u) }
    Scaffold(topBar = { TopAppBar(title = { Text("PDF") }) }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize().padding(24.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(t("Read, sign and send PDFs, and scan paper into one."), color = MaterialTheme.colorScheme.onSurfaceVariant)
            Button({ pick.launch(arrayOf("application/pdf")) }, Modifier.fillMaxWidth()) { Icon(Icons.Filled.FolderOpen, null); Spacer(Modifier.width(8.dp)); Text(t("Open a PDF")) }
            OutlinedButton({ m.sub = Sub.HearthFiles }, Modifier.fillMaxWidth()) { Icon(Icons.Filled.Folder, null); Spacer(Modifier.width(8.dp)); Text(t("Open from Files")) }
            OutlinedButton({ m.sub = Sub.Scan }, Modifier.fillMaxWidth()) { Icon(Icons.Filled.DocumentScanner, null); Spacer(Modifier.width(8.dp)); Text(t("Scan a document")) }
            Text(t("PDFs in your mail open here from the attachment."), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
fun ScanScreen(m: Model) {
    val acts = buildList {
        add(ScanAction(t("Make PDF")) { n, b -> m.pdf = PdfDoc(n, b) })
        m.pendingDraft?.let { pd -> add(ScanAction(t("Attach")) { n, b -> pd.files.add(Api.Part(n, "application/pdf", b)); m.pendingDraft = null; m.draft = pd; m.sub = Sub.None; m.tab = Section.Mail }) }
    }
    ScanPages(acts, onMessage = { m.say(it) }, onBack = { m.sub = Sub.None })
}
