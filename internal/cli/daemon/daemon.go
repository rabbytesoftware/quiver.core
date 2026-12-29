package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon/internal/stop"
	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon/internal/wait"
	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

const probeTimeout = 250 * time.Millisecond

var (
	ErrNotAnswering  = errors.New("daemon: Core is running but doesn't answer")
	ErrStillStarting = errors.New("daemon: Core is still starting")
	ErrEarlierCore   = errors.New("daemon: the Core that runs is an earlier version that can't be recognised, so it isn't stopped")
)

// stderrCaptureLimit bounds how much of the daemon's stderr file Ensure will
// ever read into memory, so a chatty long-lived daemon cannot grow the CLI's
// footprint just because its capture file keeps growing.
const stderrCaptureLimit = 4096

// boundedBuffer is an io.Writer that keeps at most max bytes, discarding the
// rest. It is safe for concurrent Write and String because the child process
// writes while Ensure may read.
type boundedBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

// newBoundedBuffer creates a new bounded buffer with the given max capacity.
func newBoundedBuffer(max int) *boundedBuffer {
	return &boundedBuffer{max: max}
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	n := len(p)

	if room := b.max - len(b.buf); room > 0 {
		if len(p) > room {
			p = p[:room]
		}
		b.buf = append(b.buf, p...)
	}

	return n, nil
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return string(b.buf)
}

type Manager struct {
	Socket        string
	Home          string
	PIDFile       string
	Start         func() (int, error)
	HomeLock      string
	BootTimeout   time.Duration
	CaptureStderr func() string

	stderrPath string

	stderrDir string
}

func NewManager() (*Manager, error) {
	user, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("daemon: resolve home dir: %w", err)
	}

	home := filepath.Join(user, ".quiver")
	m := &Manager{
		Socket:      gateway.LocalSocket(home),
		Home:        home,
		PIDFile:     filepath.Join(metadata.GetHomePath(), "quiver.pid"),
		HomeLock:    filepath.Join(metadata.GetStorePath(), paths.HomeLock),
		BootTimeout: 15 * time.Second,
	}
	m.Start = m.startSelf
	return m, nil
}

// startSelf forks the current binary as a detached daemon process.
//
// cmd.Stderr must be a real *os.File, not an io.Writer. os/exec only passes a
// fd straight to the child when Stderr is an *os.File; anything else (a
// boundedBuffer included) makes it create an os.Pipe and a copier goroutine
// in this process. This process detaches and exits right after Start, which
// closes the pipe's read end — the daemon's next write to fd 2 then raises
// SIGPIPE, and Go's runtime kills a process on SIGPIPE for fd 1/2. A plain
// file has no reader to lose, so the daemon keeps writing safely long after
// the CLI is gone.
func (m *Manager) startSelf() (int, error) {
	self, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("daemon: resolve executable: %w", err)
	}

	return m.startWith(self)
}

// startWith runs the fork-and-detach sequence against an explicit executable
// path, split out from startSelf so tests can drive cmd.Start() failures
// without needing os.Executable() to fail.
func (m *Manager) startWith(self string) (int, error) {
	cmd, path, err := buildDaemonCmdIn(self, m.stderrDir)
	if err != nil {
		return 0, err
	}

	if err := cmd.Start(); err != nil {
		if f, ok := cmd.Stderr.(*os.File); ok {
			_ = f.Close()
		}
		_ = os.Remove(path)

		return 0, fmt.Errorf("daemon: start process: %w", err)
	}

	// The child received its own fd 2 pointing at the same file when it was
	// forked; this process's handle is no longer needed.
	if f, ok := cmd.Stderr.(*os.File); ok {
		_ = f.Close()
	}

	m.stderrPath = path
	m.CaptureStderr = func() string { return readCapturedStderr(path) }

	pid := cmd.Process.Pid
	_ = cmd.Process.Release()

	return pid, nil
}

// buildDaemonCmd constructs the daemon subprocess command, wiring its stderr
// to a real temp file rather than an io.Writer — see startSelf's doc comment
// for why that distinction is the whole fix. Returned separately from
// Start() so tests can inspect the command's shape without forking it.
func buildDaemonCmd(self string) (*exec.Cmd, string, error) {
	return buildDaemonCmdIn(self, "")
}

// buildDaemonCmdIn is buildDaemonCmd with an explicit directory for the
// stderr capture file. dir empty means the OS default (os.TempDir()); a
// test passes a directory that does not exist to force os.CreateTemp's
// error path directly, identically on every OS.
func buildDaemonCmdIn(self, dir string) (*exec.Cmd, string, error) {
	stderrFile, err := os.CreateTemp(dir, "quiver-daemon-stderr-*")
	if err != nil {
		return nil, "", fmt.Errorf("daemon: create stderr capture file: %w", err)
	}

	cmd := exec.Command(self, "daemon") // #nosec G204 -- argv is a literal; self is os.Executable()
	cmd.SysProcAttr = DetachAttrs()
	cmd.Stdout = nil
	cmd.Stderr = stderrFile

	return cmd, stderrFile.Name(), nil
}

// readCapturedStderr returns up to stderrCaptureLimit bytes from the daemon's
// stderr capture file. Reading is capped rather than the writes, since the
// file is a real fd the daemon can keep writing to for its entire lifetime.
func readCapturedStderr(path string) string {
	f, err := os.Open(path) // #nosec G304 -- path is our own temp file from startSelf, not user input
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()

	buf := make([]byte, stderrCaptureLimit)

	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return ""
	}

	return string(buf[:n])
}

// cleanupStderrFile removes the temp file startSelf created for the child's
// stderr, if there is one. The child already holds its own fd to it, so
// unlinking here does not disturb a daemon that is still writing — it only
// stops one file from accumulating per boot.
func (m *Manager) cleanupStderrFile() {
	if m.stderrPath == "" {
		return
	}

	_ = os.Remove(m.stderrPath)
	m.stderrPath = ""
}

// bootFailure explains why the daemon is not answering. The daemon's own
// stderr is the useful answer when there is one; the timeout is only a
// fallback for a daemon that started and then hung.
func (m *Manager) bootFailure() string {
	if m.CaptureStderr == nil {
		return m.timeoutFailure()
	}

	out := strings.TrimSpace(m.CaptureStderr())
	if out == "" {
		return m.timeoutFailure()
	}

	return "daemon failed to start: " + lastLine(out)
}

// timeoutFailure returns the fallback message when the daemon starts but does not answer.
func (m *Manager) timeoutFailure() string {
	return fmt.Sprintf("socket %s not live after %s", m.Socket, m.BootTimeout)
}

// lastLine returns the final line of s, which is where Go prints the error
// that ended the process. s must already be trimmed and non-empty — its
// only caller guarantees both.
func lastLine(s string) string {
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}

	return s
}

// IsLive reports whether the daemon answers on its socket.
func (m *Manager) IsLive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()

	conn, err := gateway.Dial(ctx, m.Socket)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (m *Manager) Ensure(
	ctx context.Context,
) error {
	if m.IsLive() {
		return m.waitLive(ctx)
	}

	acquired, err := m.acquireBootLock()
	if err != nil {
		return err
	}
	if !acquired {
		return m.waitLive(ctx)
	}
	defer func() { _ = os.Remove(m.lockPath()) }()

	pid, err := m.Start()
	if err != nil {
		return fmt.Errorf("daemon: boot: %w", err)
	}
	defer m.cleanupStderrFile()

	if err := m.RecordPID(pid); err != nil {
		return err
	}

	return m.waitLive(ctx)
}

func (m *Manager) RecordPID(pid int) error {
	if err := os.WriteFile(m.PIDFile, []byte(strconv.Itoa(pid)), 0o600); err != nil {
		return fmt.Errorf("daemon: write pid file: %w", err)
	}
	return nil
}

func (m *Manager) lockPath() string { return m.PIDFile + ".lock" }

// acquireBootLock returns true when this process should boot the daemon.
// A lock older than BootTimeout is treated as a crashed boot and reclaimed.
func (m *Manager) acquireBootLock() (bool, error) {
	if err := os.MkdirAll(filepath.Dir(m.PIDFile), 0o750); err != nil {
		return false, fmt.Errorf("daemon: create state dir: %w", err)
	}

	f, err := os.OpenFile(m.lockPath(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_, _ = fmt.Fprintf(f, "%d", os.Getpid())
		_ = f.Close()
		return true, nil
	}
	if !os.IsExist(err) {
		return false, fmt.Errorf("daemon: acquire boot lock: %w", err)
	}

	info, statErr := os.Stat(m.lockPath())
	if statErr == nil && time.Since(info.ModTime()) > m.BootTimeout {
		_ = os.Remove(m.lockPath())
		return m.acquireBootLock()
	}
	return false, nil
}

// ReadPID returns the PID recorded at boot time.
func (m *Manager) ReadPID() (int, error) {
	raw, err := os.ReadFile(m.PIDFile)
	if err != nil {
		return 0, fmt.Errorf("daemon: read pid file: %w", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return 0, fmt.Errorf("daemon: parse pid file: %w", err)
	}
	return pid, nil
}

func (m *Manager) waitLive(
	ctx context.Context,
) error {
	err := wait.UntilReady(ctx, m.Socket, m.BootTimeout)
	isStarting := errors.Is(err, wait.ErrStarting)
	if !isStarting && !errors.Is(err, wait.ErrSilent) {
		return err
	}
	if !m.IsLive() {
		return fmt.Errorf("daemon: %s", m.bootFailure())
	}
	if isStarting {
		return ErrStillStarting
	}
	return ErrNotAnswering
}

func (m *Manager) HasStarted() bool {
	_, err := os.Lstat(m.PIDFile)
	return err == nil && filepath.Dir(m.PIDFile) == filepath.Clean(m.Home)
}

func (m *Manager) Stop(
	ctx context.Context,
) error {
	if !m.HasStarted() {
		return nil
	}
	err := m.stopper().Stop(ctx)
	if errors.Is(err, stop.ErrNobodyHolds) {
		return m.earlier()
	}
	return err
}

func (m *Manager) ForgetUnlessHeld() error {
	err := m.stopper().ForgetUnlessHeld()
	if errors.Is(err, stop.ErrHeld) {
		return m.notAnswering()
	}
	return err
}

func (m *Manager) stopper() stop.Stopper {
	return stop.New(m.Socket, m.HomeLock, m.PIDFile, m.ReadPID, m.IsLive)
}

func (m *Manager) earlier() error {
	started, err := m.ReadPID()
	if err != nil {
		return ErrEarlierCore
	}
	return fmt.Errorf("%w; if process %d is Core, end it, and the next command starts this version", ErrEarlierCore, started)
}

func (m *Manager) notAnswering() error {
	holder, err := filelock.Holder(m.HomeLock)
	if err != nil {
		return ErrNotAnswering
	}
	return fmt.Errorf("%w (process %d)", ErrNotAnswering, holder)
}
