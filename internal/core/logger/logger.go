package logger

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	lumberjack "gopkg.in/natefinch/lumberjack.v2"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

const (
	logFilename  = "Quiver.log"
	logMaxSizeMB = 5
)

// Init configures slog.Default for the lifetime of the process.
// When cfg.Enabled is false, logs go to stderr only.
// When cfg.Enabled is true, logs go to both stdout and a rotating file
// under the Quiver logs directory (~/.quiver/logs/Quiver.log).
// Each wrap, if any, decorates the handler before it becomes slog.Default.
// Returns a shutdown function that closes the log file; call it before process exit.
func Init(
	cfg config.Logger,
	wrap ...func(slog.Handler) slog.Handler,
) func() error {
	return initAt("", cfg, wrap)
}

// InitAt is Init rooted at homeDir instead of the process-level HOME — used
// when the caller was built with an explicit home override (tests, or a dev
// build's checkout-local .quiver), so logging never lands in the real
// ~/.quiver.
func InitAt(
	homeDir string,
	cfg config.Logger,
	wrap ...func(slog.Handler) slog.Handler,
) func() error {
	return initAt(homeDir, cfg, wrap)
}

func initAt(
	homeDir string,
	cfg config.Logger,
	wrap []func(slog.Handler) slog.Handler,
) func() error {
	handler, end := buildHandler(homeDir, cfg)
	for _, decorate := range wrap {
		handler = decorate(handler)
	}
	slog.SetDefault(slog.New(handler))
	return end
}

func nothingToEnd() error {
	return nil
}

func buildHandler(
	homeDir string,
	cfg config.Logger,
) (handler slog.Handler, end func() error) {
	opts := &slog.HandlerOptions{Level: parseLevel(cfg.Level)}
	if !cfg.Enabled {
		return slog.NewTextHandler(os.Stderr, opts), nothingToEnd
	}
	logsPath, err := logsIn(homeDir)
	if err != nil {
		return slog.NewTextHandler(os.Stderr, opts), nothingToEnd
	}

	file := &lumberjack.Logger{
		Filename:  filepath.Join(logsPath, logFilename),
		MaxSize:   logMaxSizeMB,
		Compress:  true,
		LocalTime: true,
	}
	both := &tee{outputs: []io.WriteCloser{file, newOutlet(os.Stdout)}}
	return slog.NewJSONHandler(both, opts), both.Close
}

func logsIn(
	homeDir string,
) (string, error) {
	if homeDir == "" {
		return paths.Logs()
	}
	return paths.LogsAt(homeDir)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug", "trace":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error", "fatal", "panic":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
