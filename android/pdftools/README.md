# pdftools: the PDF viewer, signer and scanner for the phone apps

One library for Halyard and Hearth. It reads a PDF, lets the person draw or type a signature, add text, initials or a date, drag it onto a page and flatten it in, and it scans paper with the camera into a clean multi-page PDF. Nothing leaves the phone.

It has two halves that move together, both in this repository:

| Half | Where | What |
|---|---|---|
| Go | `pdftools/` (module `github.com/patrickryan01/halyard`, package `pdftools`) | `Stamp` flattens a picture onto a page, `FromImages` builds a PDF from pictures, `PageCount`. Uses pdfcpu (Apache-2.0). |
| Android | `android/pdftools` (Gradle library `:pdftools`, `ai.embernet.pdftools`) | Compose screens `PdfViewer` and `ScanPages`; OpenCV (Apache-2.0) edge detection, CameraX, the system PDF renderer. |

## API (stable; a change here is a major version of the app line)

```kotlin
// once, in Application.onCreate
PdfTools.writer = object : PdfWriter { stamp(...), fromImages(...) }   // calls the Go package through the app's own gomobile library
PdfTools.t = { english -> translated }                                // the app's translator; optional

PdfViewer(name, bytes, actions = listOf(PdfAction("Reply with this PDF") { name, bytes -> ... }), onBack, onMessage)
ScanPages(actions = listOf(ScanAction("Make PDF") { name, pdf -> ... }), onMessage)
signedName("Lease.pdf")   // "Lease-signed.pdf"
```

The viewer's own menu has Save to this device; the app adds everything else (reply, send, share, save to its files) as `PdfAction`s that get the PDF as it is now, signature included. The scanner hands the finished PDF to the app's `ScanAction`s.

## Using it from another app (Hearth)

Go side: `go get github.com/patrickryan01/halyard@<tag>` and write the same few lines Halyard's `mobile/mobile.go` has (`SignPDF` over `pdftools.Stamp`, a `PDFBuilder` over `pdftools.FromImages`), bound with the app's other gomobile packages in one AAR (two gomobile AARs in one app clash, both carry libgojni.so). Then `GoPdfWriter` is ten lines (see `android/app/.../PdfGlue.kt`).

Gradle side, a source dependency pinned to a halyard tag: the app's CI checks out `patrickryan01/halyard` at that tag into a sibling folder and its `settings.gradle.kts` says

```kotlin
include(":pdftools")
project(":pdftools").projectDir = file("../halyard/android/pdftools")
```

then `implementation(project(":pdftools"))`. The module needs `compileSdk 36`, `minSdk 28`, Kotlin 2.0.21 with the Compose plugin, and the Compose BOM 2025.02.00 (it declares them as `api`, so the app gets them).

## Tests

Go: `go test ./pdftools` builds a three page scan, signs page two, and checks the page count and that a bad page is refused. Android: the `android` workflow builds the module with the app on every change under `android/`, `mobile/` or `pdftools/`.
