package ai.embernet.pdftools

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Typeface
import android.graphics.pdf.PdfRenderer
import android.os.ParcelFileDescriptor
import java.io.ByteArrayOutputStream
import java.io.File

/** Writes onto PDFs and builds them from scans. The apps implement it with the Go `pdftools` package bound by gomobile. */
interface PdfWriter {
    /** Flattens a picture onto a page (1 based). x, y and w are fractions of the page from the top left, h of its height. */
    fun stamp(pdf: ByteArray, page: Int, png: ByteArray, x: Double, y: Double, w: Double, h: Double): ByteArray

    /** One PDF with a page per picture (JPEG or PNG), in order. */
    fun fromImages(pages: List<ByteArray>): ByteArray
}

/** Set once at start. */
object PdfTools {
    lateinit var writer: PdfWriter

    /** The app's translator: English in, the person's language out. */
    var t: (String) -> String = { it }
}

internal fun t(s: String) = PdfTools.t(s)

/** An action the app adds to the viewer's menu, such as Reply with this PDF. It gets the PDF as it is now, with any signature placed. */
class PdfAction(val label: String, val run: (name: String, bytes: ByteArray) -> Unit)

/** Renders pages with the system's own PDFium based renderer; one page at a time. */
internal class PdfPages(ctx: Context, bytes: ByteArray) : AutoCloseable {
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

internal fun Bitmap.png(): ByteArray = ByteArrayOutputStream().also { compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()

/** Typed text as a transparent picture, for a typed signature, initials, a date or a note. */
internal fun textPicture(text: String, script: Boolean, color: Int = 0xFF101828.toInt()): Bitmap {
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

/** "Lease.pdf" becomes "Lease-signed.pdf". */
fun signedName(n: String): String {
    val base = n.removeSuffix(".pdf").removeSuffix(".PDF")
    return if (base.endsWith("-signed")) "$base.pdf" else "$base-signed.pdf"
}
