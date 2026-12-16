package flint

import (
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
