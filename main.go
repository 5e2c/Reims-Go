package main

import (
	"embed"
	"os"

	"github.com/Nwflower/reims-go/internal/cli"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed assets/logo.png
var trayIconPNG []byte

func main() {
	args := os.Args[1:]
	if cli.IsCommand(args) {
		attachConsole()
		os.Exit(cli.Main(args))
	}
	launch, _ := cli.ParseWindowArgs(args)

	app := NewApp()
	app.launch = launch
	err := wails.Run(&options.App{
		Title:       "Reims-Go",
		StartHidden: launch.Background,
		// One window per user. A second launch — double-click, or `reims-go vm
		// start` handing a VM over — goes to the running one instead.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               cli.InstanceID,
			OnSecondInstanceLaunch: app.onSecondInstance,
		},
		Width:     1120,
		Height:    740,
		MinWidth:  920,
		MinHeight: 600,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 28, G: 28, B: 30, A: 255},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			CustomTheme: &windows.ThemeSettings{
				DarkModeTitleBar:  windows.RGB(28, 28, 30),
				DarkModeTitleText: windows.RGB(245, 245, 247),
				DarkModeBorder:    windows.RGB(58, 58, 62),
			},
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
