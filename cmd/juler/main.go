package main

import (
	"log"
	"os"
	"path/filepath"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"

	"juler/internal/automation"
	"juler/internal/github"
	"juler/internal/jules"
	"juler/internal/storage"
	"juler/internal/ui"
)

func main() {
	// Initialize Fyne app
	fyneApp := app.NewWithID("com.juler.app")
	fyneApp.Settings().SetTheme(&ui.JulerTheme{})

	// Set up data directory
	dataDir := getDataDir()
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	// Initialize storage
	store, err := storage.NewStorage(dataDir)
	if err != nil {
		log.Fatalf("Failed to initialize storage: %v", err)
	}

	// Initialize API clients
	config := store.GetConfig()
	cachePath := filepath.Join(dataDir, "session_cache.json")
	julesClient := jules.NewClient(config.JulesAPIKey, cachePath)
	githubClient := github.NewClient(config.GitHubToken)

	// Initialize automation engine
	engine := automation.NewEngine(julesClient, githubClient, store)

	// Create and run the main window
	mainWindow := fyneApp.NewWindow("Juler - Jules Automation")
	mainWindow.SetIcon(ui.AppIconResource)
	mainWindow.Resize(fyne.NewSize(1200, 800))
	mainWindow.CenterOnScreen()

	// Implement tray icon for desktop
	if desk, ok := fyneApp.(desktop.App); ok {
		m := fyne.NewMenu("Juler",
			fyne.NewMenuItem("Show", func() {
				mainWindow.Show()
			}),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Quit", func() {
				engine.Stop()
				fyneApp.Quit()
			}),
		)
		desk.SetSystemTrayMenu(m)
		desk.SetSystemTrayIcon(ui.AppIconResource)
	}

	// Create the main UI
	mainUI := ui.NewMainUI(mainWindow, store, engine, julesClient, githubClient)
	mainWindow.SetContent(mainUI.Content())

	// Set up close intercept to hide instead of close if setting is enabled
	mainWindow.SetCloseIntercept(func() {
		if store.GetConfig().MinimizeToTray {
			mainWindow.Hide()
		} else {
			engine.Stop()
			fyneApp.Quit()
		}
	})

	// Ensure cleanup if window is actually closed (e.g. by system or app.Quit)
	mainWindow.SetOnClosed(func() {
		engine.Stop()
	})

	mainWindow.ShowAndRun()
}

func getDataDir() string {
	// Use user's app data directory
	configDir, err := os.UserConfigDir()
	if err != nil {
		// Fallback to current directory
		return ".juler"
	}
	return filepath.Join(configDir, "juler")
}
