// Command client is the Windows client for the register.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/clbi/B-tdelsbasen/client/desktop"
	"github.com/clbi/B-tdelsbasen/client/update"
)

// version is set by -ldflags "-X main.version=1.2.3". A program without it
// was built by a developer and does not update itself.
var version string

func main() {
	config, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Join(config, "Batdelsbasen")

	var app *application.App
	ui, err := desktop.New(desktop.UserSettings{Dir: dir}, assets(), func(url string) error {
		return app.Browser.OpenURL(url)
	}, desktop.Drives)
	if err != nil {
		log.Fatal(err)
	}
	var window *application.WebviewWindow
	app = application.New(application.Options{
		Name:   "Båtdelsbasen",
		Assets: application.AssetOptions{Handler: ui, DisableLogging: true},
		Windows: application.WindowsOptions{
			WebviewUserDataPath:   filepath.Join(dir, "webview"),
			AdditionalBrowserArgs: browserArgs,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "se.batdelsbasen.client",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				window.Restore()
				window.Focus()
			},
		},
	})
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Båtdelsbasen",
		Width:            1280,
		Height:           800,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	})
	ui.Version = version
	if version != "" {
		updates, err := update.New(app.Updater, version, releasesURL)
		if err != nil {
			log.Fatal(err)
		}
		ui.Updates = updates
		app.OnShutdown(updates.Close)
		go updates.Run(context.Background(), updateInterval)
	}
	go ui.AutoBackup(context.Background(), time.Minute)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
