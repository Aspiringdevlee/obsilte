package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

var currentVersion = "dev"

const releaseRepo = "https://github.com/Aspiringdevlee/obsilte"

//go:embed all:frontend
var assets embed.FS

func main() {
	sub, err := fs.Sub(assets, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	capture := &CaptureService{}
	updates := &UpdateService{}

	app := application.New(application.Options{
		Name:        "OBS Lite",
		Description: "Minimal screen recorder",
		Services: []application.Service{
			application.NewService(capture),
			application.NewService(updates),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(sub),
		},
		OnShutdown: capture.shutdown,
	})
	capture.app = app
	updates.app = app

	if currentVersion != "dev" {
		gh, err := github.New(github.Config{
			Repository:    releaseRepo,
			ChecksumAsset: "SHA256SUMS",
		})
		if err != nil {
			log.Fatalf("github.New: %v", err)
		}
		if err := app.Updater.Init(updater.Config{
			CurrentVersion: currentVersion,
			Providers:      []updater.Provider{gh},
		}); err != nil {
			log.Fatalf("Updater.Init:  %v", err)
		}
		updates.enabled = true

		menu := app.Menu.New()
		app.Menu.SetApplicationMenu(menu)
		appMenu := menu.AddSubmenu("App")
		appMenu.Add("Check for Updates...").OnClick(func(*application.Context) {
			updates.Install()
		})
		appMenu.Add("Quit").OnClick(func(*application.Context) {
			app.Quit()
		})
	}

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "OBS Lite",
		Width:            1100,
		Height:           720,
		MinWidth:         800,
		MinHeight:        560,
		BackgroundColour: application.NewRGB(18, 18, 22),
		URL:              "/",
	})

	go updates.backgroundCheck()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
