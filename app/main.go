package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mgueregath/rs109m/app/internal/registry"
)

// The frontend is built into frontend/dist and embedded into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Typed event emitted while a read/write job runs.
	application.RegisterEvent[JobStatus]("job")
}

func main() {
	path, err := registry.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	store, err := registry.Open(path)
	if err != nil {
		log.Fatal(err)
	}

	app := application.New(application.Options{
		Name:        "RS-109M Configurator",
		Description: "Configurator for RS-109M AIS Net Locator buoys (old and new firmware)",
		Services: []application.Service{
			application.NewService(NewDeviceService(store)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "RS-109M Configurator",
		Width:     1120,
		Height:    760,
		MinWidth:  900,
		MinHeight: 620,
		URL:       "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
