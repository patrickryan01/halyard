package ai.embernet.pdftools

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import androidx.compose.foundation.layout.*
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import android.view.View
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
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
    var below by remember { mutableIntStateOf(0) }
    val activity = LocalContext.current.findActivity()
    // fully expanded: a sheet parked at half height clips the button at its foot, which is where the taskbar sits
    ModalBottomSheet(onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), contentWindowInsets = { WindowInsets(0, 0, 0, 0) }) {
        val sheetView = LocalView.current
        val pad = with(LocalDensity.current) { sheetBottomInset(below).toDp() }
        Column(Modifier.padding(bottom = pad).onGloballyPositioned {
            val decor = activity?.window?.decorView ?: return@onGloballyPositioned
            below = pxBelow(sheetView.rootView, decor)
        }, content = content)
    }
}

/** How far the sheet's window reaches below the activity's own window: the taskbar, which reports no inset to a dialog. */
private fun pxBelow(sheetRoot: View, decor: View): Int {
    val a = IntArray(2); val b = IntArray(2)
    sheetRoot.getLocationOnScreen(a); decor.getLocationOnScreen(b)
    return ((a[1] + sheetRoot.height) - (b[1] + decor.height)).coerceAtLeast(0)
}

/** The bottom inset, in px, a sheet leaves clear: the largest of its own window's, the activity's, and the gap below the activity. */
@Composable
fun sheetBottomInset(below: Int): Int {
    val density = LocalDensity.current
    val own = WindowInsets.tappableElement.union(WindowInsets.navigationBars).getBottom(density)
    val activity = LocalContext.current.findActivity()
    val host = activity?.window?.decorView?.let { ViewCompat.getRootWindowInsets(it) }
        ?.getInsets(WindowInsetsCompat.Type.tappableElement() or WindowInsetsCompat.Type.navigationBars())?.bottom ?: 0
    return sheetBottomPx(own, host, below)
}

/** The largest of the insets, so a sheet clears whichever window reports the taskbar. */
fun sheetBottomPx(vararg px: Int): Int = px.maxOrNull() ?: 0

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}
