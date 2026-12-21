package ai.embernet.pdftools

import android.graphics.Bitmap
import org.opencv.android.OpenCVLoader
import org.opencv.android.Utils
import org.opencv.core.*
import org.opencv.imgproc.Imgproc
import kotlin.math.hypot
import kotlin.math.max

enum class ScanLook { Color, Gray, BlackWhite }

/** Document edge detection, flattening and clean up, with OpenCV (Apache-2.0). Nothing leaves the phone. */
object Scanner {
    private var ok = false

    @Synchronized
    fun init(): Boolean { if (!ok) ok = OpenCVLoader.initLocal(); return ok }

    /** The four corners of the page as fractions of the picture, top left, top right, bottom right, bottom left. Falls back to the whole frame. */
    fun detect(src: Bitmap): List<Pair<Float, Float>> {
        val whole = listOf(0.04f to 0.04f, 0.96f to 0.04f, 0.96f to 0.96f, 0.04f to 0.96f)
        if (!init()) return whole
        val rgba = Mat(); Utils.bitmapToMat(src, rgba)
        val scale = 500.0 / max(rgba.rows(), rgba.cols())
        val small = Mat(); Imgproc.resize(rgba, small, Size(), scale, scale, Imgproc.INTER_AREA)
        val gray = Mat(); Imgproc.cvtColor(small, gray, Imgproc.COLOR_RGBA2GRAY)
        Imgproc.GaussianBlur(gray, gray, Size(5.0, 5.0), 0.0)
        val edges = Mat(); Imgproc.Canny(gray, edges, 60.0, 180.0)
        Imgproc.dilate(edges, edges, Imgproc.getStructuringElement(Imgproc.MORPH_RECT, Size(3.0, 3.0)))
        val contours = ArrayList<MatOfPoint>()
        Imgproc.findContours(edges, contours, Mat(), Imgproc.RETR_LIST, Imgproc.CHAIN_APPROX_SIMPLE)
        contours.sortByDescending { Imgproc.contourArea(it) }
        val total = small.rows() * small.cols().toDouble()
        var best: List<Pair<Float, Float>>? = null
        for (c in contours.take(8)) {
            if (Imgproc.contourArea(c) < total * 0.2) break
            val c2f = MatOfPoint2f(*c.toArray())
            val approx = MatOfPoint2f()
            Imgproc.approxPolyDP(c2f, approx, 0.02 * Imgproc.arcLength(c2f, true), true)
            if (approx.rows() == 4 && Imgproc.isContourConvex(MatOfPoint(*approx.toArray()))) {
                best = order(approx.toArray().map { (it.x / small.cols()).toFloat() to (it.y / small.rows()).toFloat() })
                break
            }
        }
        listOf(rgba, small, gray, edges).forEach { it.release() }
        return best ?: whole
    }

    private fun order(p: List<Pair<Float, Float>>): List<Pair<Float, Float>> {
        val tl = p.minBy { it.first + it.second }; val br = p.maxBy { it.first + it.second }
        val tr = p.maxBy { it.first - it.second }; val bl = p.minBy { it.first - it.second }
        return listOf(tl, tr, br, bl)
    }

    /** Flattens the page inside the four corners and cleans it up. */
    fun flatten(src: Bitmap, corners: List<Pair<Float, Float>>, look: ScanLook): Bitmap {
        if (!init()) return src
        val w = src.width.toDouble(); val h = src.height.toDouble()
        val pts = corners.map { Point(it.first * w, it.second * h) }
        val wTop = hypot(pts[1].x - pts[0].x, pts[1].y - pts[0].y); val wBot = hypot(pts[2].x - pts[3].x, pts[2].y - pts[3].y)
        val hL = hypot(pts[3].x - pts[0].x, pts[3].y - pts[0].y); val hR = hypot(pts[2].x - pts[1].x, pts[2].y - pts[1].y)
        val outW = max(wTop, wBot).coerceAtLeast(100.0); val outH = max(hL, hR).coerceAtLeast(100.0)
        val rgba = Mat(); Utils.bitmapToMat(src, rgba)
        val m = Imgproc.getPerspectiveTransform(MatOfPoint2f(*pts.toTypedArray()), MatOfPoint2f(Point(0.0, 0.0), Point(outW, 0.0), Point(outW, outH), Point(0.0, outH)))
        val warped = Mat(); Imgproc.warpPerspective(rgba, warped, m, Size(outW, outH), Imgproc.INTER_CUBIC)
        val rgb = Mat(); Imgproc.cvtColor(warped, rgb, Imgproc.COLOR_RGBA2RGB)
        val out = when (look) {
            ScanLook.Color -> evenLight(rgb)
            ScanLook.Gray -> { val g = Mat(); Imgproc.cvtColor(evenLight(rgb), g, Imgproc.COLOR_RGB2GRAY); g }
            ScanLook.BlackWhite -> {
                val g = Mat(); Imgproc.cvtColor(rgb, g, Imgproc.COLOR_RGB2GRAY)
                val bw = Mat(); Imgproc.adaptiveThreshold(g, bw, 255.0, Imgproc.ADAPTIVE_THRESH_GAUSSIAN_C, Imgproc.THRESH_BINARY, 41, 14.0); bw
            }
        }
        val result = Bitmap.createBitmap(out.cols(), out.rows(), Bitmap.Config.ARGB_8888)
        val rgbaOut = Mat()
        Imgproc.cvtColor(out, rgbaOut, if (out.channels() == 1) Imgproc.COLOR_GRAY2RGBA else Imgproc.COLOR_RGB2RGBA)
        Utils.matToBitmap(rgbaOut, result)
        listOf(rgba, warped, rgb, out, rgbaOut).forEach { it.release() }
        return result
    }

    /** Takes out shadows and a grey cast by dividing by the paper's own brightness. */
    private fun evenLight(rgb: Mat): Mat {
        val bg = Mat()
        val k = (max(rgb.cols(), rgb.rows()) / 12) or 1
        Imgproc.medianBlur(rgb, bg, if (k % 2 == 0) k + 1 else k)
        val out = Mat()
        org.opencv.core.Core.divide(rgb, bg, out, 255.0, CvType.CV_8UC3)
        bg.release()
        return out
    }
}
