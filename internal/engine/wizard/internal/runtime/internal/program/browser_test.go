package program_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type nobodys struct{}

func (nobodys) Is(
	proclist.Entry,
	[]string,
) bool {
	return false
}

func (nobodys) Among(
	[]proclist.Entry,
	domainRuntime.Process,
) []domainRuntime.ProcessID {
	return nil
}

type standIn struct {
	process domainRuntime.ProcessID
}

func (s standIn) Is(
	entry proclist.Entry,
	_ []string,
) bool {
	return entry.ProcessID == s.process
}

func (s standIn) Among(
	_ []proclist.Entry,
	process domainRuntime.Process,
) []domainRuntime.ProcessID {
	if process.IsBrowser {
		return nil
	}
	return []domainRuntime.ProcessID{s.process}
}

func (f family) started() domainRuntime.Process {
	return domainRuntime.Process{ProcessID: f.parent, Family: domainRuntime.Family{Group: f.parent.PID}}
}

func TestSignal_TheChildIsThePersonsBrowser_OnlyTheOthersEnd(
	t *testing.T,
) {
	for _, kind := range everyKind {
		t.Run(string(kind), func(
			t *testing.T,
		) {
			f := startFamily(t)
			spared := program.New(f.list, standIn{process: f.child}, patiently, f.started())

			require.NoError(t, spared.Signal(kind))

			require.NoError(t, spared.AwaitEnd(t.Context(), patience))
			assert.Nil(t, spared.Left())
			assert.False(t, f.list.IsRunning(f.parent))
			assert.True(t, f.list.IsRunning(f.child))
		})
	}
}

func TestLeft_TheBrowserIsTheArrowItself_AllCount(
	t *testing.T,
) {
	f := startFamily(t)
	itself := program.New(f.list, standIn{process: f.parent}, patiently, f.started())

	require.NotNil(t, itself.Left())
	assert.True(t, itself.Left().IsBrowser)
	assert.Len(t, itself.Rest(), 2)
}

func TestWithout_WhatIsApart_DoesNotCountButIsSignalledWithTheWhole(
	t *testing.T,
) {
	f := startFamily(t)
	whole := f.open(f.parent)
	require.NotNil(t, whole.Left())
	self, err := os.Executable()
	require.NoError(t, err)
	rest := whole.Without(func(
		entry proclist.Entry,
	) bool {
		return entry.ProcessID == f.child
	})

	entries := rest.Rest()
	require.Len(t, entries, 1)
	assert.Equal(t, f.parent, entries[0].ProcessID)
	assert.Equal(t, filepath.Base(self), filepath.Base(entries[0].Path))

	f.leave()
	assert.True(t, rest.Linger(t.Context(), patience/2, patience, func(domainRuntime.Process) {}))
	assert.Equal(t, f.child, whole.Left().ProcessID)
	require.NoError(t, whole.Signal(everyKind[2]))
	f.requireAllGone(t)
}

func TestLinger_OneGoesOnPastThePatience_SaysSo(
	t *testing.T,
) {
	f := startFamily(t)

	assert.False(t, f.openImpatient(f.parent).Linger(t.Context(), patience/2, patience, func(domainRuntime.Process) {}))
}
