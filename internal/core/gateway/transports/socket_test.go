package transports_test

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway/transports"
)

func tempSocketPath(
	t *testing.T,
) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "qv-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	return filepath.Join(dir, "s")
}

func leaveUnansweredSocket(
	t *testing.T,
	path string,
) {
	t.Helper()
	ln, err := net.Listen("unix", path)
	require.NoError(t, err)
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	require.NoError(t, ln.Close())
}

func TestSocketTransport_Listen_Fresh(t *testing.T) {
	path := tempSocketPath(t)

	transport := transports.NewSocket(path)

	ln, err := transport.Listen()
	require.NoError(t, err)
	defer ln.Close()

	_, err = os.Stat(path)
	assert.NoError(t, err, "socket file should exist after Listen")
}

func TestSocketTransport_Listen_Permissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits not enforced on Windows")
	}
	path := tempSocketPath(t)

	transport := transports.NewSocket(path)

	ln, err := transport.Listen()
	require.NoError(t, err)
	defer ln.Close()

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestSocketTransport_Listen_StaleSocket(t *testing.T) {
	path := tempSocketPath(t)

	// Simulate a crash: create the socket but prevent auto-removal on close.
	// Go's net.Listen removes the file on Close() by default; SetUnlinkOnClose(false)
	// leaves the file behind, reproducing what happens after a daemon crash.
	stale, err := net.Listen("unix", path)
	require.NoError(t, err)
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	stale.Close()

	transport := transports.NewSocket(path)

	ln, err := transport.Listen()
	require.NoError(t, err)
	defer ln.Close()

	conn, err := net.Dial("unix", path)
	require.NoError(t, err)
	conn.Close()
}

// TestSocketTransport_Listen_CreatesMissingParentDirectory is the regression
// test for a genuine first boot: PrepareGateway (internal/internal.go) now
// binds this before internal.New has run at all, which used to be what
// created the Quiver home directory itself (via core.New's log file) before
// this ever tried to bind inside it. On a machine with no ~/.quiver yet,
// nothing else creates that directory ahead of this call any more.
func TestSocketTransport_Listen_CreatesMissingParentDirectory(t *testing.T) {
	dir := tempSocketPath(t) + "-missing-parent"
	path := filepath.Join(dir, "quiver.sock")
	t.Cleanup(func() { os.RemoveAll(dir) })

	_, err := os.Stat(dir)
	require.True(t, os.IsNotExist(err), "the parent directory must not exist yet -- that is the condition under test")

	transport := transports.NewSocket(path)

	ln, err := transport.Listen()
	require.NoError(t, err, "Listen must create its own missing parent directory rather than assuming something else already has")
	defer ln.Close()

	conn, err := net.Dial("unix", path)
	require.NoError(t, err)
	conn.Close()
}

// A merely-missing parent directory no longer proves a Listen error: Listen
// now creates it (see TestSocketTransport_Listen_CreatesMissingParentDirectory),
// and CI's Docker runner has permission to create one anywhere, unlike a
// non-root workstation where "/nonexistent" happened to fail for a different
// reason. A path through a regular file has no directory entries under it,
// so MkdirAll fails there regardless of the caller's privilege level.
func TestSocketTransport_Listen_ListenError(t *testing.T) {
	f, err := os.CreateTemp("", "qv-listen-error-*")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	t.Cleanup(func() { os.Remove(f.Name()) })

	transport := transports.NewSocket(filepath.Join(f.Name(), "subdir", "quiver.sock"))

	_, err = transport.Listen()
	assert.Error(t, err)
}

func TestSocketTransport_Listen_DaemonAlreadyRunning(t *testing.T) {
	path := tempSocketPath(t)

	active, err := net.Listen("unix", path)
	require.NoError(t, err)
	defer active.Close()

	go func() {
		conn, err := active.Accept()
		if err != nil {
			return
		}
		conn.Close()
	}()

	transport := transports.NewSocket(path)

	_, err = transport.Listen()
	assert.ErrorIs(t, err, transports.ErrDaemonRunning)
}

func TestSocketTransport_Listen_ChmodError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod is not applied on Windows")
	}
	path := tempSocketPath(t)
	restore := transports.SetChmod(func(string, os.FileMode) error {
		return os.ErrPermission
	})
	defer restore()

	transport := transports.NewSocket(path)

	_, err := transport.Listen()
	assert.ErrorIs(t, err, os.ErrPermission)

	_, statErr := os.Stat(path)
	assert.True(t, os.IsNotExist(statErr), "socket file should be cleaned up after chmod failure")
}

func TestSocketTransport_Listen_LeavesTheSocketOfWhoeverHoldsTheClaim(
	t *testing.T,
) {
	path := tempSocketPath(t)
	claim, err := filelock.TryHold(path + ".lock")
	require.NoError(t, err)
	defer claim.Close()
	leaveUnansweredSocket(t, path)
	before, err := os.Stat(path)
	require.NoError(t, err)

	_, err = transports.NewSocket(path).Listen()

	require.ErrorIs(t, err, transports.ErrDaemonRunning)
	after, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, os.SameFile(before, after))
}

func TestSocketTransport_Listen_ClaimThatCannotBeMade(
	t *testing.T,
) {
	path := tempSocketPath(t)
	require.NoError(t, os.Mkdir(path+".lock", 0o700))

	_, err := transports.NewSocket(path).Listen()

	require.Error(t, err)
	assert.NotErrorIs(t, err, transports.ErrDaemonRunning)
	assert.NoFileExists(t, path)
}

func TestSocketTransport_Listen_AfterARefusalTheClaimIsFree(
	t *testing.T,
) {
	path := tempSocketPath(t)
	older, err := net.Listen("unix", path)
	require.NoError(t, err)
	_, err = transports.NewSocket(path).Listen()
	require.ErrorIs(t, err, transports.ErrDaemonRunning)
	require.NoError(t, older.Close())

	ln, err := transports.NewSocket(path).Listen()

	require.NoError(t, err)
	assert.NoError(t, ln.Close())
}

func TestSocketTransport_Listen_SecondWhileTheFirstHasBoundAndDoesNotListenYet(
	t *testing.T,
) {
	path := tempSocketPath(t)
	bound := make(chan struct{})
	goOn := make(chan struct{})
	listen := func(
		network string,
		address string,
	) (net.Listener, error) {
		leaveUnansweredSocket(t, address)
		close(bound)
		<-goOn
		return listenOnOwnFile(network, address)
	}
	seams := transports.UsualSeams()
	seams.Listen = listen
	first := listenAsync(transports.NewSocketWith(path, seams))
	<-bound

	second, err := transports.NewSocket(path).Listen()
	close(goOn)
	winner := <-first

	require.NoError(t, winner.err)
	defer winner.ln.Close()
	require.ErrorIs(t, err, transports.ErrDaemonRunning)
	assert.Nil(t, second)
	assertAnswers(t, path)
}

func TestSocketTransport_Listen_TwoStartersOnALeftoverFile(
	t *testing.T,
) {
	path := tempSocketPath(t)
	leaveUnansweredSocket(t, path)
	aboutToRemove := make(chan struct{})
	goOn := make(chan struct{})
	remove := func(
		path string,
	) error {
		close(aboutToRemove)
		<-goOn
		return os.Remove(path)
	}
	seams := transports.UsualSeams()
	seams.Remove = remove
	first := listenAsync(transports.NewSocketWith(path, seams))
	<-aboutToRemove

	second, err := transports.NewSocket(path).Listen()
	close(goOn)
	winner := <-first

	require.NoError(t, winner.err)
	defer winner.ln.Close()
	require.ErrorIs(t, err, transports.ErrDaemonRunning)
	assert.Nil(t, second)
	assertAnswers(t, path)
}

type listening struct {
	ln  net.Listener
	err error
}

func listenAsync(
	transport transports.Transport,
) <-chan listening {
	done := make(chan listening, 1)
	go func() {
		ln, err := transport.Listen()
		done <- listening{ln: ln, err: err}
	}()
	return done
}

func listenOnOwnFile(
	network string,
	address string,
) (net.Listener, error) {
	if err := os.Remove(address); err != nil {
		return nil, err
	}
	return net.Listen(network, address)
}

func assertAnswers(
	t *testing.T,
	path string,
) {
	t.Helper()
	conn, err := net.Dial("unix", path)
	require.NoError(t, err)
	assert.NoError(t, conn.Close())
}

func TestSocketTransport_Listen_OnlyARefusalMakesAFileALeftover(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want error
	}{
		{name: "its backlog is full", err: transports.BacklogFull(), want: transports.ErrDaemonRunning},
		{name: "this process has no file left", err: syscall.EMFILE, want: syscall.EMFILE},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			path := tempSocketPath(t)
			leaveUnansweredSocket(t, path)
			before, err := os.Stat(path)
			require.NoError(t, err)
			seams := transports.UsualSeams()
			seams.Dial = failingDial(tc.err)

			_, err = transports.NewSocketWith(path, seams).Listen()

			require.ErrorIs(t, err, tc.want)
			after, err := os.Stat(path)
			require.NoError(t, err)
			assert.True(t, os.SameFile(before, after))
		})
	}
}

func failingDial(
	err error,
) func(
	network string,
	address string,
) (net.Conn, error) {
	return func(
		network string,
		_ string,
	) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: network, Err: os.NewSyscallError("connect", err)}
	}
}
