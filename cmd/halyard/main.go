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
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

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
		if (ev.Type != "new" && ev.Type != "chat") || a.Store.Setting("notifications", "true") != "true" {
			return
		}
		if err := platform.Notify(ev.From, ev.Subject); err != nil {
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
	// on a Mac the files and links arrive as events, possibly before the window is up: they wait until the page says it is ready
	var early struct {
		sync.Mutex
		files  []string
		mailto string
	}
	macFile := func(p string) {
		if ctx == nil {
			early.Lock()
			early.files = append(early.files, p)
			early.Unlock()
			return
		}
		runtime.WindowUnminimise(ctx)
		runtime.Show(ctx)
		openFiles([]string{p})
	}
	macURL := func(u string) {
		m := mailtoArg([]string{u})
		if m == "" {
			return
		}
		if ctx == nil {
			early.Lock()
			early.mailto = m
			early.Unlock()
			return
		}
		runtime.WindowUnminimise(ctx)
		runtime.Show(ctx)
		runtime.EventsEmit(ctx, "mailto", m)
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
			runtime.EventsOn(c, "ready", func(...interface{}) {
				early.Lock()
				files, m := early.files, early.mailto
				early.files, early.mailto = nil, ""
				early.Unlock()
				if len(files) > 0 {
					openFiles(files)
				}
				if m != "" {
					runtime.EventsEmit(c, "mailto", m)
				}
			})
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
