// Command flint-ui prepares the client SDK before the Laravel host starts.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"

	"github.com/assurrussa/flint"
)

func main() {
	client := flag.String("client", string(flint.React), "Flint client: react or vue")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := flint.PrepareUI(ctx, flint.Client(*client))
	stop()
	if err != nil {
		slog.Error("prepare Flint UI", "error", err)
		os.Exit(1)
	}
}
