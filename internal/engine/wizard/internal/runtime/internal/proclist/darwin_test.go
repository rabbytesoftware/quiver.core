//go:build darwin

package proclist

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/unix"
)

func TestAppendRunning_WhatHasNoProgram_IsLeftOut(
	t *testing.T,
) {
	tests := map[string]unix.ExternProc{
		"ended, and nobody has asked for its end yet": {P_pid: int32(os.Getpid()), P_stat: zombie},
		"gone since the list was read":                {P_pid: -1},
	}
	for name, proc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Empty(t, appendRunning(nil, &unix.KinfoProc{Proc: proc}))
		})
	}
}
