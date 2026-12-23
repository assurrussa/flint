package commands

import (
	"runtime/debug"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/assurrussa/flint/internal/buildversion"
)

const (
	defaultAssetsModuleTag = "v1.0.0"
	defaultSDKRange        = "^1.0.0"
)

var currentFlintVersion = func() string {
	info, _ := debug.ReadBuildInfo()
	return buildversion.Flint(info)
}

// OverrideFlintVersionForTest temporarily overrides the detected Flint version
// for tests and returns a restore callback.
func OverrideFlintVersionForTest(version string) func() {
	prev := currentFlintVersion
	currentFlintVersion = func() string { return version }
	return func() {
		currentFlintVersion = prev
	}
}

func isPrerelease(v string) bool {
	return semver.IsValid(v) && semver.Prerelease(v) != ""
}

func sdkDependencySpec(v string) string {
	if isPrerelease(v) {
		return strings.TrimPrefix(v, "v")
	}
	return defaultSDKRange
}

func assetsModuleTag(v string) string {
	if semver.IsValid(v) {
		return v
	}
	return defaultAssetsModuleTag
}

func npmInstallSpec(v string) string {
	if isPrerelease(v) {
		return "@" + strings.TrimPrefix(v, "v")
	}
	return "@latest"
}

func goUpgradeTag(v string) string {
	if isPrerelease(v) {
		return "@" + v
	}
	return "@latest"
}
