package ai.embernet.halyard

import ai.embernet.pdftools.sheetBottomPx
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** A bottom sheet is its own edge to edge window, so one that skips the taskbar inset puts its action button under the taskbar on a tablet. */
class SheetInsetTest {
    @Test fun theLargestInsetWins() {
        assertEquals(0, sheetBottomPx())
        assertEquals(120, sheetBottomPx(0, 120, 48))
        assertEquals(48, sheetBottomPx(48, 0))
    }

    @Test fun everySheetGoesThroughHalyardSheet() {
        val roots = listOf(File("src/main"), File("../pdftools/src/main"), File("../ember-ui")).filter { it.exists() }
        assertTrue("source roots not found from ${File(".").absolutePath}", roots.size >= 2)
        val offenders = roots.flatMap { r -> r.walkTopDown().filter { it.isFile && it.extension == "kt" && it.name != "HalyardSheet.kt" }.toList() }
            .filter { f -> f.readText().let { it.contains("ModalBottomSheet(") || it.contains("BottomSheetDialog") || it.contains("decorFitsSystemWindows = false") } }
            .map { it.path }
        assertTrue("these files open a bottom sheet or an edge to edge dialog without HalyardSheet: $offenders", offenders.isEmpty())
    }
}
