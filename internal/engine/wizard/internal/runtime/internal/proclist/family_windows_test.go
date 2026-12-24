//go:build windows

package proclist

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestFamily_OnlyWhatStartedAfterItsParent_BelongsToIt(
	t *testing.T,
) {
	self, parent := os.Getpid(), os.Getppid()
	rows := []windows.ProcessEntry32{
		{ProcessID: uint32(self), ParentProcessID: uint32(parent)},
		{ProcessID: uint32(parent), ParentProcessID: uint32(self)},
	}
	own, err := newSystem().Identify(self)
	require.NoError(t, err)

	fromSelf, fromParent := newFamily(rows), newFamily(rows)
	fromSelf.add(self, isProcess(own))
	fromParent.add(parent, startedSince(time.Time{}))

	assert.Equal(t, []domainRuntime.ProcessID{own}, fromSelf.members)
	assert.Contains(t, fromParent.members, own)
}

func TestFamily_NumberBelongsToAnother_IsEmpty(
	t *testing.T,
) {
	stranger := domainRuntime.ProcessID{PID: os.Getpid(), Birth: "another"}

	members, err := newSystem().Family(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: stranger}}, []domainRuntime.ProcessID{stranger})

	require.NoError(t, err)
	assert.Empty(t, members)
}
