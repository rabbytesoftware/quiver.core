//go:build windows

package proclist

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestBelongs_ByBirth(
	t *testing.T,
) {
	birth := time.Date(2026, time.December, 24, 8, 0, 0, 0, time.UTC)
	self := identityOf(os.Getpid(), birth)
	stranger := domainRuntime.ProcessID{PID: self.PID, Birth: "another"}
	tests := map[string]struct {
		belongs belongs
		want    bool
	}{
		"the process itself":        {isProcess(self), true},
		"another with its number":   {isProcess(stranger), false},
		"started with its parent":   {startedSince(birth), true},
		"started before its parent": {startedSince(birth.Add(time.Second)), false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, tc.belongs(windows.CurrentProcess(), birth))
		})
	}
}
