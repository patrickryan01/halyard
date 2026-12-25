package ai.embernet.pdftools

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import androidx.compose.foundation.layout.*
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat

/**
 * The one bottom sheet every Halyard screen uses. A sheet is its own window drawn edge to edge, so on a tablet with a persistent
 * taskbar it reaches under the taskbar and the button at its foot cannot be tapped. The sheet keeps its content clear of the
 * navigation bar, the taskbar (the tappable element inset) and the same insets as the activity beneath it, taking the largest.
 * A source check in the app's unit tests fails the build when ModalBottomSheet is used anywhere else.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HalyardSheet(onDismiss: () -> Unit, content: @Composable ColumnScope.() -> Unit) {
    ModalBottomSheet(onDismiss, contentWindowInsets = { WindowInsets(0, 0, 0, 0) }) {
        Column(Modifier.padding(bottom = sheetBottomInset()), content = content)
    }
}

/** The bottom inset a sheet leaves clear, from its own window and from the activity that opened it. */
@Composable
fun sheetBottomInset(): Dp {
    val density = LocalDensity.current
    val own = WindowInsets.tappableElement.union(WindowInsets.navigationBars).getBottom(density)
    val activity = LocalContext.current.findActivity()
    val host = activity?.window?.decorView?.let { ViewCompat.getRootWindowInsets(it) }
        ?.getInsets(WindowInsetsCompat.Type.tappableElement() or WindowInsetsCompat.Type.navigationBars())?.bottom ?: 0
    return with(density) { sheetBottomPx(own, host).toDp() }
}

/** The largest of the insets, so a sheet clears whichever window reports the taskbar. */
fun sheetBottomPx(vararg px: Int): Int = px.maxOrNull() ?: 0

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}
