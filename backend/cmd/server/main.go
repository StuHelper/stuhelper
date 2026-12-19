package main

import (
	"log/slog"
	"os"

	"github.com/StuHelper/stuhelper/backend/pkg/app"
)

func main() {
	app.ConfigureLogging(os.Stderr)
	if err := app.New().CLI(os.Args[1:]); err != nil {
		slog.Error("command failed", "error", err.Error())
		os.Exit(1)
	}
}
