// Package sourcefiles carries the license and notice files that sit in the repository, inside the program, so the About screen
// shows the same text that is checked in. The files are read by internal/about.
package sourcefiles

import "embed"

// FS holds the license, the third party notices and the notices that ship beside the vendored web bundles.
//
//go:embed LICENSE NOTICES/*.txt internal/office/NOTICE.md internal/office/static/*-licenses.txt internal/office/static/fonts/LICENSES.txt internal/office/static/spell/LICENSE.txt ui/web/vendor/embedpdf/LICENSE ui/web/vendor/embedpdf/PDFIUM-LICENSE
var FS embed.FS
