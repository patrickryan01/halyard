package ai.embernet.halyard

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.Settings
import androidx.core.content.FileProvider
import java.io.File

/**
 * Halyard on the phone opens PDFs (and takes pictures and PDFs sent to it from other apps). Android has no switch an app can flip to
 * become the default for a file type: the person chooses Halyard and taps Always in the system's Open with window (ACTION_VIEW with a
 * resolver), or clears another app's default under that app's Open by default settings (Settings.ACTION_APPLICATION_DETAILS_SETTINGS).
 * Nothing here changes a default; each step ends in a window the system shows.
 */
object DefaultApp {
    enum class State { Halyard, NoneChosen, Other }

    private fun viewPdf(uri: Uri? = null) = Intent(Intent.ACTION_VIEW).setDataAndType(uri ?: Uri.parse("content://x/x.pdf"), "application/pdf")

    private fun resolved(ctx: Context) = ctx.packageManager.resolveActivity(viewPdf(), PackageManager.MATCH_DEFAULT_ONLY)

    fun state(ctx: Context): State {
        val pkg = resolved(ctx)?.activityInfo?.packageName ?: return State.NoneChosen
        return when (pkg) {
            ctx.packageName -> State.Halyard
            "android" -> State.NoneChosen // the system's own chooser: nothing is set yet
            else -> State.Other
        }
    }

    /** Opens the window where the person confirms the choice. */
    fun choose(ctx: Context) {
        val pkg = resolved(ctx)?.activityInfo?.packageName
        if (state(ctx) == State.Other && pkg != null) {
            ctx.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$pkg")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            return
        }
        // a one page PDF through our own provider: with no default set, the system asks which app, and Always makes it the choice
        val f = File(ctx.cacheDir, "share/halyard-default-app.pdf").also { it.parentFile?.mkdirs(); it.writeText(SAMPLE) }
        val u = FileProvider.getUriForFile(ctx, ctx.packageName + ".files", f)
        ctx.startActivity(viewPdf(u).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    private const val SAMPLE = "%PDF-1.1\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
        "3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 120]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj\n" +
        "4 0 obj<</Length 58>>stream\nBT /F1 14 Tf 20 60 Td (Choose Halyard, then tap Always) Tj ET\nendstream endobj\n" +
        "5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>endobj\ntrailer<</Root 1 0 R/Size 6>>\n%%EOF\n"
}
