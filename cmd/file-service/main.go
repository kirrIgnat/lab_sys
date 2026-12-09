package main

import (
	"context"
	"database/sql"
	"fmt"
	_ "github.com/lib/pq"
	"log/slog"
	"os"
	"storage/internal/config"
	"storage/internal/file"
	"storage/internal/httpx"
	"storage/internal/storage"
	"time"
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
	timeout, e := config.Timeout()
	if e != nil {
		return e
	}
	nodes, e := config.Nodes()
	if e != nil {
		return e
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		return e
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e = db.PingContext(ctx); e != nil {
		return fmt.Errorf("postgres: %w", e)
	}
	rows, err := db.QueryContext(ctx, "SELECT state FROM files LIMIT 0")
	if err != nil {
		return fmt.Errorf("schema unavailable: apply migrations 001 and 002: %w", err)
	}
	rows.Close()
	svc := &file.Service{Repo: &file.PostgresRepository{DB: db}, Storage: storage.NewClient(timeout), Selector: &storage.RoundRobinSelector{}, Nodes: nodes}
	workerCtx, stopWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); svc.RunCleanup(workerCtx) }()
	defer func() { stopWorker(); <-workerDone }()
	h := &file.Handler{Service: svc, MaxBytes: max, Ping: db.PingContext}
	return httpx.Run(config.Env("HTTP_ADDR", ":8080"), h.Routes())
}
