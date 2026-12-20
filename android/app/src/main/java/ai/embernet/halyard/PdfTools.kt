package ai.embernet.halyard

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Typeface
import android.graphics.pdf.PdfRenderer
import android.net.Uri
import android.os.ParcelFileDescriptor
import ai.embernet.mobile.Mobile
import java.io.ByteArrayOutputStream
import java.io.File

/** A PDF held on the phone: where it came from, and the message to reply to with the signed copy. */
class PdfDoc(val name: String, var bytes: ByteArray, val replyTo: Msg? = null, val hearthSpace: String = "")

/** Renders pages with the system's own PDFium based renderer; one page at a time. */
class PdfPages(ctx: Context, bytes: ByteArray) : AutoCloseable {
    private val file = File.createTempFile("view", ".pdf", ctx.cacheDir).apply { writeBytes(bytes) }
    private val pfd = ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
    private val r = PdfRenderer(pfd)
    val count get() = r.pageCount

    @Synchronized
    fun size(i: Int): Pair<Int, Int> = r.openPage(i).use { it.width to it.height }

    @Synchronized
    fun render(i: Int, widthPx: Int): Bitmap = r.openPage(i).use { p ->
        val h = (widthPx.toFloat() * p.height / p.width).toInt().coerceAtLeast(1)
        val bmp = Bitmap.createBitmap(widthPx, h, Bitmap.Config.ARGB_8888)
        bmp.eraseColor(android.graphics.Color.WHITE)
        p.render(bmp, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
        bmp
    }

    override fun close() { try { r.close(); pfd.close() } catch (_: Exception) {}; file.delete() }
}

fun Bitmap.png(): ByteArray = ByteArrayOutputStream().also { compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()

/** Typed text as a transparent picture, for a typed signature, initials, a date or a note. */
fun textPicture(text: String, script: Boolean, color: Int = 0xFF101828.toInt()): Bitmap {
    val p = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        this.color = color
        textSize = 120f
        typeface = if (script) Typeface.create(Typeface.SERIF, Typeface.BOLD_ITALIC) else Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL)
        if (script) textSkewX = -0.2f
    }
    val w = p.measureText(text).toInt() + 40
    val h = (p.fontMetrics.bottom - p.fontMetrics.top).toInt() + 20
    val b = Bitmap.createBitmap(w.coerceAtLeast(40), h, Bitmap.Config.ARGB_8888)
    Canvas(b).drawText(text, 20f, 10f - p.fontMetrics.top, p)
    return b
}

/** Flattens the picture into the page. x, y, w are fractions of the page from the top left. */
fun stamp(pdf: ByteArray, page: Int, png: ByteArray, x: Double, y: Double, w: Double, h: Double): ByteArray =
    Mobile.signPDF(pdf, (page + 1).toLong(), png, x, y, w, h, 0.0)

fun Model.openPdfBytes(ctx: Context, name: String, b: ByteArray, replyTo: Msg? = null) {
    pdf = PdfDoc(name, b, replyTo)
}

fun Model.openPdfUri(ctx: Context, u: Uri) {
    val b = ctx.contentResolver.openInputStream(u)?.use { it.readBytes() } ?: return say(t("That file could not be opened"))
    openPdfBytes(ctx, uriName(ctx, u).ifEmpty { "document.pdf" }, b)
}

fun Model.attachUri(ctx: Context, d: Draft, u: Uri) {
    val b = ctx.contentResolver.openInputStream(u)?.use { it.readBytes() } ?: return
    d.files.add(Api.Part(uriName(ctx, u), ctx.contentResolver.getType(u) ?: "application/octet-stream", b))
}
