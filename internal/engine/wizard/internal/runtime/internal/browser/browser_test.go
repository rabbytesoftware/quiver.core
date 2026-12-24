package browser

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type byPath struct {
	program string
	wrapper string
}

func (b byPath) isNamed(
	word string,
) bool {
	return word == "the-browser"
}

func (b byPath) isIt(
	entry proclist.Entry,
) bool {
	return entry.Path == b.program
}

func (b byPath) isCalledLike(
	entry proclist.Entry,
) bool {
	return filepath.Base(entry.Path) == b.wrapper
}

func with(
	theirs person,
) *browser {
	return &browser{chosen: &chosen{find: func() (person, bool) { return theirs, theirs != nil }, now: time.Now}}
}

func running(
	pid int,
	parent int,
	path string,
) proclist.Entry {
	return proclist.Entry{ProcessID: numbered(pid), Parent: parent, Path: path, Name: filepath.Base(path)}
}

func numbered(
	pid int,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{PID: pid, Birth: "1"}
}

func pidsOf(
	processes []domainRuntime.ProcessID,
) []int {
	pids := make([]int, 0, len(processes))
	for _, process := range processes {
		pids = append(pids, process.PID)
	}
	return pids
}

func started(
	own ...string,
) domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: numbered(1), Own: own}}
}

func sparing(
	process domainRuntime.Process,
	pids ...int,
) domainRuntime.Process {
	for _, pid := range pids {
		process.Spared = append(process.Spared, numbered(pid))
	}
	return process
}

var (
	theBrowser = filepath.FromSlash("/usr/lib/browser/browser")
	theOpener  = filepath.FromSlash("/usr/bin/xdg-open")
	theApp     = filepath.FromSlash("/opt/app/app")
	appFolder  = filepath.FromSlash("/opt/app")
)

func TestAmong_TheBrowserAndAllItStarted(
	t *testing.T,
) {
	theirs := byPath{program: theBrowser}
	opened := []proclist.Entry{
		running(1, 0, theApp), running(2, 1, theOpener), running(3, 2, theBrowser), running(4, 3, "/usr/lib/browser/tab"),
	}
	stillOpening := append(opened, running(5, 2, "/usr/bin/other"))
	tests := map[string]struct {
		theirs  person
		entries []proclist.Entry
		process domainRuntime.Process
		want    []int
	}{
		"with who opened it":        {theirs, opened, started(appFolder), []int{3, 4, 2}},
		"who opened it does more":   {theirs, stillOpening, started(appFolder), []int{3, 4}},
		"the opener has nobody yet": {theirs, opened[:2], started(appFolder), nil},
		"the opener is the command": {theirs, opened[1:], domainRuntime.Process{Family: domainRuntime.Family{ProcessID: numbered(2)}}, []int{3, 4}},
		"nobody knows the browser":  {nil, opened, started(appFolder), nil},
		"nobody is there":           {theirs, nil, started(appFolder), nil},
		"another is chosen since":   {byPath{program: "/opt/new/new"}, opened[2:], sparing(started(appFolder), 3), []int{3, 4}},
		"nobody is chosen any more": {nil, opened[2:], sparing(started(appFolder), 3), []int{3, 4}},
		"the arrow brought it":      {theirs, opened, started(filepath.Dir(theBrowser)), nil},
		"the arrow is the browser":  {theirs, opened, domainRuntime.Process{Family: domainRuntime.Family{IsBrowser: true}}, nil},
		"the browser started the arrow's": {
			theirs, append(opened, running(6, 3, theApp)), started(appFolder), []int{3, 4, 2},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got := with(tc.theirs).Among(tc.entries, tc.process)

			assert.ElementsMatch(t, tc.want, pidsOf(got))
		})
	}
}

func TestAmong_TakenByItsName_IsSaidOnceWithNumberAndPath(
	t *testing.T,
) {
	printed := &bytes.Buffer{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(printed, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	theirs := with(byPath{program: theBrowser, wrapper: "browser"})
	elsewhere := filepath.FromSlash("/opt/vendor/browser")
	entries := []proclist.Entry{running(1, 0, theApp), running(77, 1, elsewhere), running(78, 1, theBrowser)}

	assert.Len(t, theirs.Among(entries, started(appFolder)), 2)
	assert.Len(t, theirs.Among(entries, sparing(started(appFolder), 77, 78)), 2)

	var said struct {
		PID  int    `json:"pid"`
		Path string `json:"path"`
	}
	require.NoError(t, json.Unmarshal(printed.Bytes(), &said), "one line")
	assert.Equal(t, 77, said.PID)
	assert.Equal(t, elsewhere, said.Path)
}

func TestIs_AnArrowsOwnProgramIsTheBrowserOnlyIfItReallyIs(
	t *testing.T,
) {
	theirs := with(byPath{program: theBrowser, wrapper: "browser"})
	alike := running(5, 1, filepath.Join(appFolder, "browser"))

	assert.True(t, theirs.Is(running(5, 1, theBrowser), []string{filepath.Dir(theBrowser)}))
	assert.False(t, theirs.Is(alike, []string{appFolder}))
	assert.True(t, theirs.Is(alike, nil))
	assert.False(t, with(nil).Is(alike, nil))
	assert.NotNil(t, New())
}

func TestIsNamedIn_OnlyWhenTheCommandLaunchesIt(
	t *testing.T,
) {
	self, err := os.Executable()
	require.NoError(t, err)
	self, err = filepath.EvalSymlinks(self)
	require.NoError(t, err)
	theirs := with(byPath{program: self})
	tests := map[string]bool{
		"the-browser":                             true,
		"the-browser --new-window x":              true,
		`"` + self + `" --new`:                    true,
		`cd x && "` + self + `"`:                  true,
		`A=1 start "" the-browser`:                true,
		`sh -c "cd x && the-browser"`:             true,
		"flatpak run --branch=stable the-browser": true,
		"env -- the-browser":                      true,
		"cd the-browser && the-browser":           true,
		"pkill the-browser; the-browser":          true,
		"cd the-browser && ./start.sh":            false,
		`cd "` + self + `" && ./start.sh`:         false,
		"pkill the-browser; ./app":                false,
		"killall -q the-browser; ./app":           false,
		"taskkill /IM the-browser & app":          false,
		"./app --browser the-browser":             false,
		"./app --browser=the-browser":             false,
		`sh -c "./app --browser the-browser"`:     false,
		"echo the-browser":                        false,
		"which the-browser":                       false,
		"rm -rf the-browser":                      false,
		"command -v the-browser || exit 1; ./app": false,
		"setsid --wait the-browser":               true,
		"":                                        false,
		"xdg-open https://the-browser.example":    false,
		"start https://example.com":               false,
		"./app":                                   false,
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			assert.Equal(t, want, theirs.IsNamedIn(line, nil))
			assert.False(t, with(nil).IsNamedIn(line, nil))
		})
	}
}
