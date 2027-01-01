// Command halyard is the desktop app: the Go core and the web UI in a
// native window.
//
// Why Wails v2 rather than a local web server in a separate webview: the
// window, the menu and the single instance lock come from one library on
// Linux (WebKitGTK) and Windows (WebView2), the UI reaches the core through
// the asset handler in the same process with no network port to protect, and
// the same UI runs unchanged in a plain browser against cmd/halyardd for
// testing.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/patrickryan01/halyard/internal/api"
	"github.com/patrickryan01/halyard/internal/app"
	"github.com/patrickryan01/halyard/internal/brand"
	"github.com/patrickryan01/halyard/internal/cli"
	"github.com/patrickryan01/halyard/internal/engine"
	"github.com/patrickryan01/halyard/internal/office"
	"github.com/patrickryan01/halyard/internal/platform"
	"github.com/patrickryan01/halyard/internal/tray"
)

func mailtoArg(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(strings.ToLower(a), "mailto:") {
			return a
		}
	}
	return ""
}

func main() {
	platform.FixGDKBackend(os.Getenv, func(k, v string) { _ = os.Setenv(k, v) })
	// "halyard send ..." and the other commands run in the terminal; with no command the window opens
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		os.Args[1] = "version"
	}
	if len(os.Args) > 1 && cli.IsCommand(os.Args[1]) {
		os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
	}
	dir, err := app.DataDir()
	if err != nil {
		log.Fatal(err)
	}
	// a windowed program has no console: keep a log next to the data, for support and for proof
	if lf, err := os.OpenFile(filepath.Join(dir, "halyard.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		log.SetOutput(lf)
	}
	a, err := app.Start(dir, "")
	if err != nil {
		log.Fatal(err)
	}
	defer a.Close()

	var ctx context.Context
	startMailto := mailtoArg(os.Args[1:])
	a.API.OnEvent(func(ev engine.Event) {
		if (ev.Type != "new" && ev.Type != "chat" && ev.Type != "reminder") || a.Store.Setting("notifications", "true") != "true" {
			return
		}
		if err := platform.Notify(ev.From, ev.Subject, a.Store.Setting("notifySound", "false") == "true"); err != nil {
			log.Printf("desktop notification failed: %v", err)
		} else {
			log.Printf("desktop notification raised: %s", ev.Subject)
		}
	})

	trayOn := a.Store.Setting("tray", "true") == "true" && os.Getenv("HALYARD_NO_TRAY") == "" && tray.Available()
	var tr *tray.Tray
	updateTray := func() {
		if tr == nil {
			return
		}
		n := 0
		fs, _ := a.Store.Folders("")
		for _, f := range fs {
			if f.Role == "inbox" {
				n += f.Unread
			}
		}
		tr.SetUnread(n)
	}
	a.API.OnEvent(func(ev engine.Event) {
		switch ev.Type {
		case "synced", "new", "accounts":
			updateTray()
		}
	})

	a.API.PickFolder = func() (string, error) {
		c := ctx
		if c == nil {
			return "", errors.New("the window is not ready yet")
		}
		return runtime.OpenDirectoryDialog(c, runtime.OpenDialogOptions{Title: "Choose a folder to show in Files"})
	}
	oh, err := newOfficeHost(dir, func() context.Context { return ctx })
	if err != nil {
		log.Printf("files from this computer are not available: %v", err)
	} else {
		a.API.Office = oh
	}
	// a file named on the command line, or handed over by a second launch, opens in Documents once the page is up
	openFiles := func(args []string) {
		if ctx == nil || oh == nil {
			return
		}
		for _, p := range fileArgs(args) {
			// a PDF opens in the PDF tool, with every edit, signature and form it has; everything else opens in its editor
			if office.Ext(p) == "pdf" {
				runtime.EventsEmit(ctx, "openpdf", map[string]string{"id": api.RegisterPDF(p), "name": filepath.Base(p)})
				continue
			}
			if v, err := oh.OpenPath(p); err == nil {
				runtime.EventsEmit(ctx, "openfile", v)
			} else {
				log.Printf("could not open %s: %v", p, err)
			}
		}
	}
	// on a Mac the files and links arrive as events at any moment, including before the page is up: they wait until the page says it is ready
	var held pending
	deliver := func(files, mails []string) {
		log.Printf("handed to the page: %d files, %d links", len(files), len(mails))
		runtime.WindowUnminimise(ctx)
		runtime.Show(ctx)
		if len(files) > 0 {
			openFiles(files)
		}
		for _, m := range mails {
			runtime.EventsEmit(ctx, "mailto", m)
		}
	}
	macFile := func(p string) {
		if held.file(p) {
			log.Printf("a file from Finder waits for the page: %s", filepath.Base(p))
			return
		}
		deliver([]string{p}, nil)
	}
	macURL := func(u string) {
		m := mailtoArg([]string{u})
		if m == "" {
			return
		}
		if held.mail(m) {
			log.Printf("a link from Finder waits for the page")
			return
		}
		deliver(nil, []string{m})
	}
	wvDir, err := webviewDir()
	if err != nil {
		log.Fatal(err)
	}
	setAppID()
	err = wails.Run(&options.App{
		Title: brand.Name,
		// closing with changes that are not on disk asks the window what to do about them first
		OnBeforeClose: func(c context.Context) bool {
			if oh != nil && !oh.quitting && oh.anyDirty() {
				runtime.WindowUnminimise(c)
				runtime.Show(c)
				runtime.EventsEmit(c, "beforeclose")
				return true
			}
			return false
		},
		OnShutdown: func(context.Context) {
			if oh != nil {
				oh.Shutdown()
			}
		},
		HideWindowOnClose: trayOn,
		StartHidden:       trayOn && a.Store.Setting("startMinimized", "false") == "true",
		Width:             1280,
		Height:            820,
		MinWidth:          900,
		MinHeight:         560,
		AssetServer:       &assetserver.Options{Handler: a.API.Handler()},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: brand.ID,
			OnSecondInstanceLaunch: func(d options.SecondInstanceData) {
				if ctx == nil {
					return
				}
				runtime.WindowUnminimise(ctx)
				runtime.Show(ctx)
				if m := mailtoArg(d.Args); m != "" {
					runtime.EventsEmit(ctx, "mailto", m)
				}
				openFiles(d.Args)
			},
		},
		OnStartup: func(c context.Context) {
			ctx = c
			applyWindowIcon()
			fitWindow(c)
			if trayOn {
				show := func() { runtime.WindowUnminimise(c); runtime.Show(c) }
				tr = tray.Start(brand.Name, tray.Actions{
					Open:    show,
					Compose: func() { show(); runtime.EventsEmit(c, "mailto", "mailto:") },
					Check:   func() { a.Engine.SyncNow("") },
					Quit:    func() { runtime.Quit(c) },
				})
				updateTray()
			}
			// a file an assistant opened through Hearth brings the window forward, so it is not opened out of sight in the tray
			go func() {
				ch, stop := a.Engine.Subscribe()
				defer stop()
				for ev := range ch {
					if ev.Type == "open" {
						runtime.WindowUnminimise(c)
						runtime.Show(c)
					}
				}
			}()
			// the page says ready after every load and unready as it goes, so a reload never loses a file or a link
			runtime.EventsOn(c, "ready", func(...interface{}) {
				files, mails := held.markReady()
				log.Printf("the page is ready, %d files and %d links were waiting", len(files), len(mails))
				if len(files)+len(mails) > 0 {
					deliver(files, mails)
				}
			})
			runtime.EventsOn(c, "unready", func(...interface{}) { held.markUnready() })
			if len(fileArgs(os.Args[1:])) > 0 {
				runtime.EventsOn(c, "ready", func(...interface{}) { openFiles(os.Args[1:]) })
			}
			if startMailto != "" {
				// the page is not loaded yet; it asks for this when it starts
				runtime.EventsOn(c, "ready", func(...interface{}) { runtime.EventsEmit(c, "mailto", startMailto) })
			}
		},
		Mac:     macOptions(brand.Name, "Email that does its job and gets out of your way.", macFile, macURL),
		Linux:   &linux.Options{ProgramName: brand.Slug, Icon: tray.AppIcon(), WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand},
		Windows: &windows.Options{WebviewIsTransparent: false, DisableWindowIcon: false, WebviewUserDataPath: wvDir},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// fitWindow keeps the window on a small screen. The window opens 1280 by 820; on a 1280 by 800 display that put its bottom edge under the
// taskbar and cut off the message box and the Send button. It takes the screen's size less room for a taskbar or panel and a margin.
func fitWindow(c context.Context) {
	scr, err := runtime.ScreenGetAll(c)
	if err != nil || len(scr) == 0 {
		return
	}
	cur := scr[0]
	for _, s := range scr {
		if s.IsCurrent || s.IsPrimary {
			cur = s
			if s.IsCurrent {
				break
			}
		}
	}
	w, h := 1280, 820
	if cur.Size.Width > 0 && cur.Size.Width-32 < w {
		w = max(cur.Size.Width-32, 900)
	}
	if cur.Size.Height > 0 && cur.Size.Height-96 < h {
		h = max(cur.Size.Height-96, 560)
	}
	if w != 1280 || h != 820 {
		runtime.WindowSetSize(c, w, h)
		runtime.WindowCenter(c)
	}
}
