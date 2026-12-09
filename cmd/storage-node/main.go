package main

import (
	"log/slog"
	"os"
	"storage/internal/config"
	"storage/internal/httpx"
	"storage/internal/storage"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if e := run(); e != nil {
		slog.Error("service stopped", "error", e)
		os.Exit(1)
	}
}
func run() error {
	max, e := config.MaxBytes()
	if e != nil {
		return e
	}
	node, e := storage.NewNode(config.Env("NODE_ID", "storage-1"), config.Env("DATA_DIR", "/data/files"), max)
	if e != nil {
		return e
	}
	return httpx.Run(config.Env("HTTP_ADDR", ":8081"), node.Handler())
}
