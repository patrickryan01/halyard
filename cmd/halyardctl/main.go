// Command halyardctl is the command line for the mail client: send, search, list, read and everything else the window
// does, from a terminal or a script. "halyardctl self-update" is what the background updater runs.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/patrickryan01/halyard/internal/brand"
	"github.com/patrickryan01/halyard/internal/cli"
	"github.com/patrickryan01/halyard/internal/update"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "self-update" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		var out io.Writer = os.Stdout
		if pd := os.Getenv("ProgramData"); pd != "" { // Windows: the task has no console, so it keeps a log
			_ = os.MkdirAll(filepath.Join(pd, "Halyard"), 0o755)
			if f, err := os.OpenFile(filepath.Join(pd, "Halyard", "update.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				defer f.Close()
				out = io.MultiWriter(os.Stdout, f)
				fmt.Fprintln(f, time.Now().Format(time.RFC3339), "self-update starts")
			}
		}
		if _, err := update.SelfUpdateHere(ctx, brand.Version, out); err != nil {
			fmt.Fprintln(os.Stderr, "halyard update:", err)
			if out != io.Writer(os.Stdout) {
				fmt.Fprintln(out, "halyard update:", err) // the scheduled task has no console, so the reason goes in the log
			}
			os.Exit(1)
		}
		return
	}
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
