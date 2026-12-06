package main

import (
	"log/slog"
	"os"

	"github.com/z-pr/bron/internal/app"
)

func main() {
	if err := app.RunStaff(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}
