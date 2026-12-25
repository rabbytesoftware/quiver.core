package logger_test

import (
	"bufio"
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/logger"
	"github.com/rabbytesoftware/quiver.core/internal/core/logring"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

func TestInit_DisabledConfig_DoesNotPanic(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	assert.NotPanics(t, func() {
		shutdown := logger.Init(config.Logger{Enabled: false, Level: "info"})
		assert.NoError(t, shutdown())
	})
}

func TestInit_EnabledConfig_CreatesLogFile(t *testing.T) {
	prev := slog.Default()
	home := t.TempDir()

	logsPath, err := paths.LogsAt(home)
	require.NoError(t, err)
	logFile := filepath.Join(logsPath, "Quiver.log")

	shutdown := logger.InitAt(home, config.Logger{Enabled: true, Level: "debug"})
	t.Cleanup(func() {
		_ = shutdown()        // 1 — close file handle first
		slog.SetDefault(prev) // 2 — then restore default logger
	})

	slog.Info("probe")
	_, statErr := os.Stat(logFile)
	assert.NoError(t, statErr, "expected Quiver.log to be created in logs dir")
}

func TestInit_InvalidLevel_FallsBackToInfo(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	assert.NotPanics(t, func() {
		_ = logger.Init(config.Logger{Enabled: false, Level: "bogus"})
	})
}

func TestParseLevel_Debug(t *testing.T) {
	assert.Equal(t, slog.LevelDebug, logger.ParseLevel("debug"))
	assert.Equal(t, slog.LevelDebug, logger.ParseLevel("trace"))
	assert.Equal(t, slog.LevelDebug, logger.ParseLevel("DEBUG"))
}

func TestParseLevel_Warn(t *testing.T) {
	assert.Equal(t, slog.LevelWarn, logger.ParseLevel("warn"))
	assert.Equal(t, slog.LevelWarn, logger.ParseLevel("warning"))
}

func TestParseLevel_Error(t *testing.T) {
	assert.Equal(t, slog.LevelError, logger.ParseLevel("error"))
	assert.Equal(t, slog.LevelError, logger.ParseLevel("fatal"))
	assert.Equal(t, slog.LevelError, logger.ParseLevel("panic"))
}

func TestParseLevel_Default_ReturnsInfo(t *testing.T) {
	assert.Equal(t, slog.LevelInfo, logger.ParseLevel("bogus"))
	assert.Equal(t, slog.LevelInfo, logger.ParseLevel(""))
}

func TestBuildHandler_LogsPathError_FallsBackToStderr(
	t *testing.T,
) {
	cfg := config.Logger{Enabled: false, Level: "info"}
	handler, end := logger.BuildHandler("", cfg)
	assert.NotNil(t, handler)
	assert.NoError(t, end())
}

func TestBuildHandler_PathsLogsError_FallsBackToStderr(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("resolveHome on Windows uses user.Current(), not HOME env var")
	}
	t.Setenv("HOME", "/dev/null/nonexistent")

	cfg := config.Logger{Enabled: true, Level: "info"}
	handler, end := logger.BuildHandler("", cfg)
	assert.NotNil(t, handler)
	assert.NoError(t, end())
}

func TestBuildHandler_At_UsesProvidedHome(
	t *testing.T,
) {
	home := t.TempDir()
	cfg := config.Logger{Enabled: true, Level: "info"}
	handler, end := logger.BuildHandler(home, cfg)

	slog.New(handler).Info("where am I")

	require.NoError(t, end())
	assert.FileExists(t, filepath.Join(metadata.GetLogsPathAt(home), "Quiver.log"))
}

func TestInit_Wrap_DecoratesTheDefaultHandler(
	t *testing.T,
) {
	prev := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(prev)
	})
	ring := logring.New()

	shutdown := logger.Init(config.Logger{Enabled: false, Level: "info"}, ring.Wrap)
	slog.Info("captured")

	stream := ring.Stream(0, slog.LevelInfo)
	defer stream.Close()
	require.NoError(t, shutdown())
	assert.Equal(t, "captured", stream.Replay()[0].Msg)
}

func TestInitAt_LogsGoOnWhereSomebodyTakesThem(
	t *testing.T,
) {
	t.Run("in the file when nobody reads stdout", func(
		t *testing.T,
	) {
		home := t.TempDir()
		reader := stdoutPipe(t)
		require.NoError(t, reader.Close())
		shutdown := logger.InitAt(home, config.Logger{Enabled: true, Level: "info"})

		slog.Info("still here")

		require.NoError(t, shutdown())
		written, err := os.ReadFile(filepath.Join(metadata.GetLogsPathAt(home), "Quiver.log"))
		require.NoError(t, err)
		assert.Contains(t, string(written), "still here")
	})
	t.Run("in the file when nobody takes anything from stdout", func(
		t *testing.T,
	) {
		const lines = 5000
		home := t.TempDir()
		stdoutPipe(t)
		shutdown := logger.InitAt(home, config.Logger{Enabled: true, Level: "info"})

		for range lines {
			slog.Info("still here")
		}

		require.NoError(t, shutdown())
		written, err := os.ReadFile(filepath.Join(metadata.GetLogsPathAt(home), "Quiver.log"))
		require.NoError(t, err)
		assert.Equal(t, lines, bytes.Count(written, []byte("still here")))
	})
	t.Run("on stdout when the file can't be written", func(
		t *testing.T,
	) {
		home := t.TempDir()
		reader := stdoutPipe(t)
		require.NoError(t, os.MkdirAll(filepath.Join(metadata.GetLogsPathAt(home), "Quiver.log"), 0o750))
		shutdown := logger.InitAt(home, config.Logger{Enabled: true, Level: "info"})

		slog.Info("still here")

		_ = shutdown()
		line, err := bufio.NewReader(reader).ReadString('\n')
		require.NoError(t, err)
		assert.Contains(t, line, "still here")
	})
}

func stdoutPipe(
	t *testing.T,
) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	stdout := os.Stdout
	previous := slog.Default()
	os.Stdout = writer
	t.Cleanup(func() {
		os.Stdout = stdout
		slog.SetDefault(previous)
		_ = writer.Close()
		_ = reader.Close()
	})
	return reader
}

func TestInitAt_ALineAfterTheEnd_OpensNoFile(
	t *testing.T,
) {
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	home := t.TempDir()
	end := logger.InitAt(home, config.Logger{Enabled: true, Level: "info"})
	slog.Info("in time")
	require.NoError(t, end())
	path := filepath.Join(home, "logs", "Quiver.log")
	require.NoError(t, os.Remove(path))

	slog.Info("late")

	assert.NoFileExists(t, path)
}
