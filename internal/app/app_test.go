package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/biisal/bai/internal/config"
)

func TestNewWiresLoggerBeforeDatabase(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		// Parent does not exist, so opening the sqlite file fails during migration.
		DatabasePath: filepath.Join(dir, "missing", "bai.db"),
		LogFilePath:  filepath.Join(dir, "bai.log"),
	}

	a, err := New(context.Background(), cfg, "config.json", false)
	if err == nil {
		a.Close()
		t.Fatal("expected New to fail on an unwritable database path")
	}
	if a != nil {
		t.Fatal("expected nil app on failure")
	}
	if _, statErr := os.Stat(cfg.LogFilePath); statErr != nil {
		t.Fatalf("logger should have been set up before the database: %v", statErr)
	}
}
