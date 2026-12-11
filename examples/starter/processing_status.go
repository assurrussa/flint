package main

import (
	"github.com/assurrussa/gouploads/host"

	"github.com/assurrussa/flint/integrations/mediaresizer"
	"github.com/assurrussa/flint/resource"
)

func savedVideoProcessing(file host.File, original string) resource.ProcessingResult {
	return mediaresizer.SavedProcessing(file, original)
}
