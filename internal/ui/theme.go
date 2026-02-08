package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// JulerTheme is a custom theme for the application
type JulerTheme struct{}

var _ fyne.Theme = (*JulerTheme)(nil)

// Color returns the color for the specified theme color name
func (t *JulerTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNamePrimary:
		return color.NRGBA{R: 99, G: 102, B: 241, A: 255} // Indigo-500
	case theme.ColorNameBackground:
		if variant == theme.VariantLight {
			return color.NRGBA{R: 249, G: 250, B: 251, A: 255} // Gray-50
		}
		return color.NRGBA{R: 17, G: 24, B: 39, A: 255} // Gray-900
	case theme.ColorNameButton:
		return color.NRGBA{R: 99, G: 102, B: 241, A: 255} // Indigo-500
	case theme.ColorNameDisabled:
		return color.NRGBA{R: 156, G: 163, B: 175, A: 255} // Gray-400
	case theme.ColorNameError:
		return color.NRGBA{R: 239, G: 68, B: 68, A: 255} // Red-500
	case theme.ColorNameSuccess:
		return color.NRGBA{R: 34, G: 197, B: 94, A: 255} // Green-500
	case theme.ColorNameWarning:
		return color.NRGBA{R: 245, G: 158, B: 11, A: 255} // Amber-500
	case theme.ColorNameForeground:
		if variant == theme.VariantLight {
			return color.NRGBA{R: 17, G: 24, B: 39, A: 255} // Gray-900
		}
		return color.NRGBA{R: 249, G: 250, B: 251, A: 255} // Gray-50
	case theme.ColorNameInputBackground:
		if variant == theme.VariantLight {
			return color.White
		}
		return color.NRGBA{R: 31, G: 41, B: 55, A: 255} // Gray-800
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 107, G: 114, B: 128, A: 255} // Gray-500
	case theme.ColorNameScrollBar:
		return color.NRGBA{R: 156, G: 163, B: 175, A: 128} // Gray-400 with alpha
	case theme.ColorNameSeparator:
		if variant == theme.VariantLight {
			return color.NRGBA{R: 229, G: 231, B: 235, A: 255} // Gray-200
		}
		return color.NRGBA{R: 55, G: 65, B: 81, A: 255} // Gray-700
	case theme.ColorNameHeaderBackground:
		if variant == theme.VariantLight {
			return color.NRGBA{R: 238, G: 242, B: 255, A: 255} // Indigo-50
		}
		return color.NRGBA{R: 30, G: 27, B: 75, A: 255} // Deep indigo
	case theme.ColorNameHover:
		return color.NRGBA{R: 129, G: 140, B: 248, A: 255} // Indigo-400
	}
	return theme.DefaultTheme().Color(name, variant)
}

// Font returns the font for the specified text style
func (t *JulerTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

// Icon returns the icon for the specified icon name
func (t *JulerTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

// Size returns the size for the specified size name
func (t *JulerTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNamePadding:
		return 8
	case theme.SizeNameInnerPadding:
		return 6
	case theme.SizeNameScrollBar:
		return 12
	case theme.SizeNameText:
		return 14
	case theme.SizeNameHeadingText:
		return 24
	case theme.SizeNameSubHeadingText:
		return 18
	case theme.SizeNameCaptionText:
		return 12
	case theme.SizeNameInputBorder:
		return 2
	}
	return theme.DefaultTheme().Size(name)
}
