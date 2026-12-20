package pdftools

import "os"

var testOut = os.Getenv("PDFSIGN_OUT")

func writeFile(p string, b []byte) { _ = os.WriteFile(p, b, 0o600) }
