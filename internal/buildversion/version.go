// Package buildversion identifies the installed Flint release or source revision.
package buildversion

import (
	"cmp"
	"encoding/base64"
	"os"
	"runtime/debug"
	"strings"
	"unicode"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

const (
	flintPath   = "github.com/assurrussa/flint"
	starterPath = flintPath + "/examples/starter"
)

// The starter container supplies this metadata when building without Go VCS stamps.
var sourceRevision, sourceBranchBase64 string

// Source identifies the source checkout used for a development build.
type Source struct {
	Revision string `json:"revision"`
	Branch   string `json:"branch,omitempty"`
	Modified bool   `json:"modified,omitempty"`
}

// Flint returns the effective release tag of the Flint module.
func Flint(info *debug.BuildInfo) string {
	installed := installedFlint(info)
	if installed == nil || info.Main.Path == flintPath && setting(info, "vcs.modified") == "true" {
		return ""
	}
	version := installed.Version
	if !semver.IsValid(version) || module.IsPseudoVersion(version) || strings.HasSuffix(version, "+dirty") {
		return ""
	}
	return version
}

// Development returns the Flint source revision when the caller has no release tag to display.
func Development(info *debug.BuildInfo) Source {
	installed := installedFlint(info)
	if installed == nil {
		return Source{}
	}
	pseudoRevision, _ := module.PseudoVersionRev(installed.Version)
	if info.Main.Path != flintPath && info.Main.Path != starterPath {
		return Source{Revision: shortRevision(pseudoRevision)}
	}

	revision := shortRevision(cmp.Or(sourceRevision, setting(info, "vcs.revision"), pseudoRevision))
	if revision == "" {
		return Source{}
	}
	var branch string
	if sourceRevision != "" {
		decoded, err := base64.StdEncoding.DecodeString(sourceBranchBase64)
		if err == nil {
			branch = string(decoded)
		}
	} else {
		branch = os.Getenv("FLINT_SOURCE_BRANCH")
	}
	branch = strings.TrimSpace(branch)
	if len(branch) > 255 || strings.ContainsFunc(branch, unicode.IsControl) {
		branch = ""
	}
	return Source{Revision: revision, Branch: branch, Modified: setting(info, "vcs.modified") == "true"}
}

func installedFlint(info *debug.BuildInfo) *debug.Module {
	if info == nil {
		return nil
	}
	if info.Main.Path == flintPath {
		if info.Main.Replace != nil {
			return info.Main.Replace
		}
		return &info.Main
	}
	for _, candidate := range info.Deps {
		if candidate.Path == flintPath {
			if candidate.Replace != nil {
				return candidate.Replace
			}
			return candidate
		}
	}
	return nil
}

func setting(info *debug.BuildInfo, key string) string {
	for _, entry := range info.Settings {
		if entry.Key == key {
			return entry.Value
		}
	}
	return ""
}

func shortRevision(revision string) string {
	const width = 8
	if len(revision) < width || strings.ContainsFunc(revision, func(c rune) bool {
		return (c < '0' || c > '9') && (c < 'a' || c > 'f')
	}) {
		return ""
	}
	return revision[:width]
}
