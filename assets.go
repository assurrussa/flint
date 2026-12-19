package flint

import (
	"embed"

	"github.com/assurrussa/flint/internal/clientbundle"
)

//go:embed views/app.html
var embeddedViews embed.FS

var panelViews = clientbundle.MustSub(embeddedViews, "views")

//go:embed ui/dist ui/scaffold/*/*.json ui/scaffold/*/*.ts ui/sdk/flint-react.tgz ui/sdk/flint-vue.tgz
var browserFiles embed.FS

//go:embed ui/src/native/csrf-native.js ui/src/native/csrf-worker.js ui/src/native/session-history.js
var nativeFormScripts embed.FS

type clientBundle = clientbundle.Bundle
