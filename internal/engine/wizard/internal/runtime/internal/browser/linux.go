//go:build linux

package browser

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const (
	procFolder   = "/proc"
	launchedFile = "GIO_LAUNCHED_DESKTOP_FILE="
	launchedPID  = "GIO_LAUNCHED_DESKTOP_FILE_PID="
	replaced     = " (deleted)"
)

var ofTheSystem = []string{"/bin", "/usr/bin", "/usr/local/bin", "/usr/lib", "/usr/lib64", "/usr/libexec"}

type installed struct {
	launcher launcher
	table    fs.FS
	shared   []string
}

func findDefault() (person, bool) {
	return findIn(os.DirFS(procFolder))
}

func findIn(
	table fs.FS,
) (person, bool) {
	file, isFound := defaultFile()
	if !isFound {
		return nil, false
	}
	found, isUsable := newLauncher(file)
	if !isUsable {
		return nil, false
	}
	return installed{launcher: found, table: table, shared: sharedFolders()}, true
}

func (i installed) isNamed(
	word string,
) bool {
	return i.launcher.id != "" && filepath.Base(word) == i.launcher.id
}

func (i installed) isIt(
	entry proclist.Entry,
) bool {
	return i.isInScope(entry.PID) || i.isLaunched(entry.PID) || i.isItsProgram(entry.Path)
}

func (i installed) isCalledLike(
	entry proclist.Entry,
) bool {
	return i.launcher.wrapper != "" && filepath.Base(programOf(entry.Path)) == filepath.Base(i.launcher.wrapper)
}

func (i installed) isInScope(
	pid int,
) bool {
	if i.launcher.scope == "" {
		return false
	}
	raw, err := fs.ReadFile(i.table, path.Join(strconv.Itoa(pid), "cgroup"))
	return err == nil && slices.ContainsFunc(strings.Split(string(raw), "\n"), func(
		line string,
	) bool {
		unit := path.Base(line)
		return strings.HasPrefix(unit, i.launcher.scope) && strings.HasSuffix(unit, ".scope")
	})
}

func (i installed) isLaunched(
	pid int,
) bool {
	raw, err := fs.ReadFile(i.table, path.Join(strconv.Itoa(pid), "environ"))
	if err != nil {
		return false
	}
	set := strings.Split(string(raw), "\x00")
	return slices.Contains(set, launchedFile+i.launcher.file) && slices.Contains(set, launchedPID+strconv.Itoa(pid))
}

func (i installed) isItsProgram(
	running string,
) bool {
	if i.launcher.program == "" || running == "" {
		return false
	}
	program := programOf(running)
	folder := filepath.Dir(i.launcher.program)
	return program == i.launcher.program || (filepath.Dir(program) == folder && !slices.Contains(i.shared, folder))
}

func programOf(
	running string,
) string {
	return strings.TrimSuffix(running, replaced)
}

func sharedFolders() []string {
	folders := append(filepath.SplitList(os.Getenv("PATH")), ofTheSystem...)
	shared := make([]string, 0, len(folders))
	for _, folder := range folders {
		resolved, err := filepath.EvalSymlinks(folder)
		if err != nil {
			continue
		}
		shared = append(shared, resolved)
	}
	return shared
}
