// Package buildversion identifies the installed Flint release.
package buildversion

import (
	"runtime/debug"
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// Flint returns the effective release tag of the Flint module.
func Flint(info *debug.BuildInfo) string {
	if info == nil {
		return ""
	}
	const path = "github.com/assurrussa/flint"
	if info.Main.Path == path {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.modified" && setting.Value == "true" {
				return ""
			}
		}
		return releaseVersion(&info.Main)
	}
	for _, candidate := range info.Deps {
		if candidate.Path == path {
			return releaseVersion(candidate)
		}
	}
	return ""
}

func releaseVersion(candidate *debug.Module) string {
	if candidate.Replace != nil {
		candidate = candidate.Replace
	}
	version := candidate.Version
	if !semver.IsValid(version) || module.IsPseudoVersion(version) || strings.HasSuffix(version, "+dirty") {
		return ""
	}
	return version
}
