//go:build desktop

package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sync/atomic"

	"oci-watch/internal/bridge"
	"oci-watch/internal/ociconfig"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

// Only local development bundles may resolve credentials from a checkout.
var development string

func desktopRoot(exe, dir string) string {
	if development == "true" {
		parent := filepath.Dir(exe)
		if runtime.GOOS == "darwin" {
			parent = filepath.Join(parent, "../../..")
		}
		if filepath.Base(parent) == "bin" {
			return filepath.Dir(parent)
		}
	}
	return filepath.Join(dir, "oci-watch")
}

//go:embed Info.plist
var info string

func main() {
	field := func(name string) string {
		return regexp.MustCompile("<key>" + name + "</key>\\s*<string>([^<]+)").FindStringSubmatch(info)[1]
	}
	prefs := &bridge.Preferences{Version: field("CFBundleShortVersionString"), Build: field("CFBundleVersion"),
		Select: func() (string, error) { return application.Get().Dialog.OpenFile().PromptForSingleSelection() },
		Open:   func(url string) error { return application.Get().Browser.OpenURL(url) }}

	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	root := desktopRoot(exe, dir)
	if err = os.MkdirAll(root, 0700); err != nil {
		log.Fatal(err)
	}
	if err = os.Chdir(root); err != nil {
		log.Fatal(err)
	}
	ociconfig.Quiet()
	monitor, shutdown := bridge.NewMonitor(func(name string, data ...any) bool { return application.Get().Event.Emit(name, data...) })
	defer shutdown()
	service := &bridge.Service{}
	var active atomic.Pointer[application.WebviewWindow]
	reopen := func() {
		if w := active.Load(); w != nil {
			w.Show()
			w.Focus()
		}
	}
	app := application.New(application.Options{
		Name:           "OCI Watch",
		Services:       []application.Service{application.NewService(prefs), application.NewService(service), application.NewService(monitor)},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: "com.ociwatch.desktop", OnSecondInstanceLaunch: func(application.SecondInstanceData) { reopen() }},
		OnShutdown:     shutdown,
		Assets:         application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
	})
	service.Emit = app.Event.Emit
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "OCI Watch", Width: 1060, Height: 720, MinWidth: 640, MinHeight: 460, URL: "/",
	})
	active.Store(window)
	send := desktopNotifications(app)
	restore := bridge.ConfigureDesktop(monitor, filepath.Join(dir, "oci-watch", "settings.json"), func(msg string) { send(msg, false) })
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { restore() })
	if runtime.GOOS == "darwin" {
		app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { reopen() })
		tray := app.SystemTray.New()
		tray.SetLabel("OCI")
		menu := app.NewMenu()
		menu.Add("打开 OCI Watch").OnClick(func(*application.Context) { window.Show(); window.Focus() })
		menu.Add("测试通知").OnClick(func(*application.Context) { send("这是一条测试通知", true) })
		menu.Add("退出 OCI Watch").OnClick(func(*application.Context) { app.Quit() })
		tray.SetMenu(menu)
		window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { e.Cancel(); window.Hide() })
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
