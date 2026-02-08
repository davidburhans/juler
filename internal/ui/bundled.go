package ui

import (
	_ "embed"

	"fyne.io/fyne/v2"

	_ "image/jpeg"
	_ "image/png"
)

//go:embed logo.png
var mascotData []byte

// MascotResource is the bundled transparent mascot for the application
var MascotResource = &fyne.StaticResource{
	StaticName:    "logo.png",
	StaticContent: mascotData,
}

//go:embed app_icon.png
var appIconData []byte

// AppIconResource is the bundled focused app icon for the application
var AppIconResource = &fyne.StaticResource{
	StaticName:    "app_icon.png",
	StaticContent: appIconData,
}
