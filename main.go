package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/j4pro/tridroid/internal/app"
	"github.com/j4pro/tridroid/internal/device"
	"github.com/j4pro/tridroid/internal/macos"
	"github.com/j4pro/tridroid/internal/settings"
	"github.com/j4pro/tridroid/internal/transfer"
	"github.com/j4pro/tridroid/internal/usbmtp"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[[]device.Device](app.EventDevicesChanged)
	application.RegisterEvent[[]transfer.Snapshot](app.EventTransfersChanged)
	application.RegisterEvent[app.FilesChanged](app.EventFilesChanged)
	application.RegisterEvent[app.ScanResult](app.EventScanProgress)
	application.RegisterEvent[string](app.EventHistoryChanged)
}

type wailsEmitter struct{}

func (wailsEmitter) Emit(name string, data any) {
	if a := application.Get(); a != nil {
		a.Event.Emit(name, data)
	}
}

func main() {
	home, _ := os.UserHomeDir()
	dataDir := filepath.Join(home, "Library", "Application Support", "TriDroid")

	enum, err := usbmtp.NewEnumerator()
	if err != nil {
		log.Fatal(err)
	}
	notifier := notifications.New()

	var core *app.Core
	mgr := device.NewManager(enum, time.Second, func(ds []device.Device) {
		if core != nil {
			core.OnDevicesChanged(ds)
		}
	})
	core, err = app.NewCore(app.Config{
		DataDir: dataDir, Home: home, Devices: mgr, Emitter: wailsEmitter{},
		Notify: func(title, body string) {
			_ = notifier.SendNotification(notifications.NotificationOptions{
				ID: strconv.FormatInt(time.Now().UnixNano(), 10), Title: title, Body: body})
		},
		OnSettings: func(s settings.Settings) { enum.Release = s.ReleaseClaimers },
	})
	if err != nil {
		log.Fatal(err)
	}
	enum.Release = core.Settings().ReleaseClaimers

	files := app.NewFilesService(core)
	transfers := app.NewTransferService(core)
	system := &SystemService{core: core, devices: mgr}
	life := &lifecycle{mgr: mgr, core: core, enum: enum, notifier: notifier}

	wails := application.New(application.Options{
		Name:        "TriDroid",
		Description: "Fast Android file transfer for macOS",
		Services: []application.Service{
			application.NewService(life),
			application.NewService(app.NewDeviceService(core)),
			application.NewService(files),
			application.NewService(transfers),
			application.NewService(app.NewSettingsService(core)),
			application.NewService(system),
			application.NewService(notifier),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: thumbnailMiddleware(core, mgr),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	window := wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "TriDroid",
		Width:          1240,
		Height:         800,
		MinWidth:       980,
		MinHeight:      640,
		EnableFileDrop: true,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 52,
			Backdrop:                application.MacBackdropNormal,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(246, 245, 241),
		URL:              startURL(),
	})
	system.window = window

	window.OnWindowEvent(events.Common.WindowFilesDropped, func(ev *application.WindowEvent) {
		paths := ev.Context().DroppedFiles()
		target := ev.Context().DropTargetDetails()
		if len(paths) == 0 || target == nil {
			return
		}
		dev := target.Attributes["data-dev"]
		storage, _ := strconv.ParseUint(target.Attributes["data-storage"], 10, 32)
		dir := target.Attributes["data-dir"]
		if dev == "" || storage == 0 {
			return
		}
		go func() {
			if _, err := transfers.Upload(transfer.JobSpec{DeviceID: dev, StorageID: uint32(storage), Sources: paths, DestDir: dir}); err != nil {
				wailsEmitter{}.Emit("app:error", err.Error())
			}
		}()
	})

	macos.SetPromiseHandler(system.fulfilPromise)

	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
}

// lifecycle starts and stops background work with the app.
type lifecycle struct {
	mgr      *device.Manager
	core     *app.Core
	enum     *usbmtp.Enumerator
	notifier *notifications.NotificationService
}

func (l *lifecycle) ServiceStartup(ctx contextLike, _ application.ServiceOptions) error {
	l.mgr.Start(ctx)
	go func() {
		if ok, _ := l.notifier.CheckNotificationAuthorization(); !ok {
			_, _ = l.notifier.RequestNotificationAuthorization()
		}
	}()
	return nil
}

func (l *lifecycle) ServiceShutdown() error {
	l.mgr.Stop()
	l.core.Close()
	return l.enum.Close()
}

// startURL lets TRIDROID_START (e.g. "?view=transfers&tab=history") open a given screen, for demos,
// screenshots and debugging. Only a query string is accepted.
func startURL() string {
	if q := os.Getenv("TRIDROID_START"); strings.HasPrefix(q, "?") {
		return "/" + q
	}
	return "/"
}
