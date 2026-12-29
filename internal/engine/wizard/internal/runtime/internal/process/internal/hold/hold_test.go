package hold

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	roleKey   = "QUIVER_HOLD_ROLE"
	dialKey   = "QUIVER_HOLD_DIAL"
	outputKey = "QUIVER_HOLD_OUTPUT"
)

func TestMain(
	m *testing.M,
) {
	switch os.Getenv(roleKey) {
	case "core":
		beCore()
	case "program":
		beProgram()
	default:
		os.Exit(m.Run())
	}
}

func beCore() {
	program := exec.Command(os.Args[0])
	program.Env = append(os.Environ(), roleKey+"=program")
	if _, err := Start(context.Background(), program, os.Getenv(outputKey)); err != nil {
		os.Exit(1)
	}
}

func beProgram() {
	test, err := net.Dial("tcp", os.Getenv(dialKey))
	if err != nil {
		os.Exit(1)
	}
	letGo := make([]byte, 1)
	for {
		if _, err := io.ReadFull(test, letGo); err != nil {
			return
		}
		_, err := fmt.Println("printed")
		_, _ = fmt.Fprintf(test, "%t\n", err == nil)
	}
}

type stage struct {
	listener net.Listener
	output   string
}

func newStage(
	t *testing.T,
) *stage {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	output := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(output, nil, 0o600))
	return &stage{listener: listener, output: output}
}

func (s *stage) envOf(
	role string,
) []string {
	return append(os.Environ(), roleKey+"="+role, dialKey+"="+s.listener.Addr().String(), outputKey+"="+s.output)
}

func (s *stage) accept(
	t *testing.T,
) net.Conn {
	t.Helper()
	program, err := s.listener.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = program.Close() })
	return program
}

func leavingBehind(
	redirected bool,
) *exec.Cmd {
	program := os.Args[0]
	if runtime.GOOS == "windows" && redirected {
		return exec.Command("cmd", "/C", "start", "/b", program, ">nul", "2>&1")
	}
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/C", "start", "/b", program)
	}
	if redirected {
		return exec.Command("sh", "-c", `"$0" >/dev/null 2>&1 &`, program)
	}
	return exec.Command("sh", "-c", `"$0" &`, program)
}

func TestStart_TheOutputIsHeldByWhoStillHasIt(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		redirected bool
		held       bool
	}{
		{name: "a program left behind", held: true},
		{name: "a program left behind that prints elsewhere", redirected: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStage(t)
			reader, err := os.Open(s.output)
			require.NoError(t, err)
			t.Cleanup(func() { _ = reader.Close() })
			shell := leavingBehind(tc.redirected)
			shell.Env = s.envOf("program")

			awaitReleased, err := Start(t.Context(), shell, s.output)
			require.NoError(t, err)
			left := s.accept(t)
			require.NoError(t, shell.Wait())
			assert.Equal(t, tc.held, isTaken(t, s.output))

			require.NoError(t, left.Close())
			awaitReleased()
			assert.False(t, isTaken(t, s.output))
		})
	}
}

func TestStart_AProgramPrintsOnAfterWhoStartedItIsGone(
	t *testing.T,
) {
	s := newStage(t)
	core := exec.Command(os.Args[0])
	core.Env = s.envOf("core")
	require.NoError(t, core.Start())
	program := s.accept(t)
	require.NoError(t, core.Wait())

	_, err := program.Write([]byte{1})
	require.NoError(t, err)
	could := make([]byte, len("true\n"))
	_, err = io.ReadFull(program, could)

	require.NoError(t, err, "the program ended when it printed")
	assert.Equal(t, "true\n", string(could))
	printed, err := os.ReadFile(s.output)
	require.NoError(t, err)
	assert.Equal(t, "printed\n", string(printed))
}

func TestStart_WithoutAFileTheProgramStillRuns(
	t *testing.T,
) {
	for name, output := range map[string]string{"none wanted": "", "none that opens": filepath.Join(t.TempDir(), "gone", "output.log")} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t)
			program := exec.Command(os.Args[0])
			program.Env = s.envOf("program")

			awaitReleased, err := Start(t.Context(), program, output)

			require.NoError(t, err)
			require.NoError(t, s.accept(t).Close())
			awaitReleased()
			require.NoError(t, program.Wait())
		})
	}
}

func TestStart_AProgramThatDoesNotExist(
	t *testing.T,
) {
	s := newStage(t)

	_, err := Start(t.Context(), exec.Command(filepath.Join(t.TempDir(), "nothing")), s.output)

	require.ErrorIs(t, err, os.ErrNotExist)
	assert.False(t, isTaken(t, s.output))
}

func TestAwaitFree_AFileThatIsGoneIsFree(
	t *testing.T,
) {
	awaitFree(filepath.Join(t.TempDir(), "gone"))
}
