package main

import (
	"context"
	"embed"
	"log"
	"path/filepath"
	"time"

	"github.com/olinone/pendulum/internal/broker"
	"github.com/olinone/pendulum/internal/diagnostics"
	"github.com/olinone/pendulum/internal/settings"
	"github.com/olinone/pendulum/internal/vault"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	if cfgDir, err := settings.ConfigDir(); err == nil && cfgDir != "" {
		if err := diagnostics.InitDefault(filepath.Join(cfgDir, "logs"), AppVersion); err != nil {
			log.Printf("diagnostics init failed: %v", err)
		}
		defer diagnostics.CloseDefault()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg, _ := settings.Load()
	keyStore := vault.NewKeyStore(time.Duration(cfg.AutoLockMinutes) * time.Minute)
	defer keyStore.Lock()

	pendulumService := NewPendulumService(keyStore)

	ipcServer := broker.NewServer("", keyStore)
	ipcServer.SetActiveWorkspaceProvider(pendulumService.currentDir)
	ipcServer.SetPluginManager(pendulumService.PluginManager())
	go func() {
		defer diagnostics.Recover("broker-ipc")
		if err := ipcServer.Start(ctx); err != nil {
			log.Printf("broker IPC server stopped: %v", err)
		}
	}()

	app := application.New(application.Options{
		Name:        "Pendulum",
		Description: "Local, secure, Git-friendly REST client",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(pendulumService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	keyStore.SetOnLock(func() {
		if pm := pendulumService.PluginManager(); pm != nil {
			pm.ClearAllCaches()
		}
		app.Event.Emit("vault:locked")
	})

	menu := app.NewMenu()
	appMenu := menu.AddSubmenu("Pendulum")
	appMenu.AddRole(application.About)
	appMenu.AddSeparator()
	appMenu.Add("Settings…").SetAccelerator("CmdOrCtrl+,").OnClick(func(_ *application.Context) {
		app.Event.Emit("settings:open")
	})
	appMenu.AddSeparator()
	appMenu.AddRole(application.Hide)
	appMenu.AddRole(application.HideOthers)
	appMenu.AddRole(application.UnHide)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	app.Menu.Set(menu)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Pendulum",
		Width:            1280,
		Height:           800,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
