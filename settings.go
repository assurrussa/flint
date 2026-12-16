package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// SettingGroup identifies a section of the settings navigation.
type SettingGroup = panelweb.SettingGroup

const (
	SettingInterface  = panelweb.SettingInterface
	SettingAppearance = panelweb.SettingAppearance
	SettingSecurity   = panelweb.SettingSecurity
	SettingProject    = panelweb.SettingProject
)

// Setting contributes a component or local host link to Settings.
type Setting = panelweb.Setting

const settingsItemsProp = panelweb.SettingsItemsProp

// settingsReturn preserves the translated button labels on built-in settings pages.
func settingsReturn(r *web.Request) (href, label string) { return panelweb.SettingsReturn(r) }
