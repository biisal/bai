// Package app owns the process-wide dependencies shared by the TUI and the web
// server: logger, database, notifier, broker and agent gateway.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"

	"github.com/biisal/bai/internal/agent"
	"github.com/biisal/bai/internal/config"
	"github.com/biisal/bai/internal/db"
	repo "github.com/biisal/bai/internal/db/sqlc"
	"github.com/biisal/bai/internal/logger"
	"github.com/biisal/bai/internal/notifier"
	broker "github.com/biisal/bai/internal/pubsub"
)

type App struct {
	Config     *config.Config
	ConfigPath string
	DB         *repo.Queries
	Broker     broker.Service
	Gateway    *agent.Gateway
	Notifier   *notifier.Notifier

	conn    *sql.DB
	logFile *os.File
}

func New(ctx context.Context, cfg *config.Config, configPath string, dev bool) (*App, error) {
	level := slog.LevelInfo
	if dev {
		level = slog.LevelDebug
	}
	logFile, err := logger.SetUpLogger(cfg.LogFilePath, level)
	if err != nil {
		return nil, fmt.Errorf("set up logger: %w", err)
	}

	conn, err := db.Connect(cfg.DatabasePath)
	if err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := db.Migrate(ctx, conn); err != nil {
		_ = conn.Close()
		_ = logFile.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	queries := repo.New(conn)
	n := notifier.New()
	b := broker.New()
	gateway, err := agent.NewGateway(ctx, queries, b, cfg, n)
	if err != nil {
		n.Close()
		_ = conn.Close()
		_ = logFile.Close()
		return nil, err
	}

	return &App{
		Config:     cfg,
		ConfigPath: configPath,
		DB:         queries,
		Broker:     b,
		Gateway:    gateway,
		Notifier:   n,
		conn:       conn,
		logFile:    logFile,
	}, nil
}

func (a *App) Close() {
	a.Notifier.Close()
	if err := a.conn.Close(); err != nil {
		slog.Error("close database", "error", err)
	}
	if err := a.logFile.Close(); err != nil {
		slog.Error("close log file", "error", err)
	}
}
