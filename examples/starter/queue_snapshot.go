package main

import (
	"context"
	"errors"

	"github.com/assurrussa/flint"
)

func (v *videoRuntime) readQueueSnapshot(ctx context.Context) (flint.QueueSnapshot, error) {
	if v.queueSnapshot == nil {
		return flint.QueueSnapshot{}, errors.New("upload finalization backend has not started")
	}
	return v.queueSnapshot(ctx)
}
