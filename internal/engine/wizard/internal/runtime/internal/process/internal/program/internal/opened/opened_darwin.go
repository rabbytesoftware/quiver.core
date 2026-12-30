package opened

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	ownPrograms    = "kern.proc.uid"
	argumentsOf    = "kern.procargs2"
	zombie         = 5
	argumentsCount = 4
)

func pathsOf(
	_ context.Context,
	executables []string,
) (map[int32]string, error) {
	programs, err := unix.SysctlKinfoProcSlice(ownPrograms, os.Getuid())
	if err != nil {
		return nil, fmt.Errorf("list programs: %w", err)
	}

	paths := make(map[int32]string)
	for i := range programs {
		program := &programs[i].Proc
		if program.P_stat == zombie || !hasNameOf(executables, unix.ByteSliceToString(program.P_comm[:])) {
			continue
		}
		paths[program.P_pid] = pathOf(int(program.P_pid))
	}
	return paths, nil
}

func hasNameOf(
	executables []string,
	shortened string,
) bool {
	return shortened != "" && slices.ContainsFunc(executables, func(
		executable string,
	) bool {
		return strings.HasPrefix(filepath.Base(executable), shortened)
	})
}

func pathOf(
	pid int,
) string {
	arguments, err := unix.SysctlRaw(argumentsOf, pid)
	if err != nil || len(arguments) < argumentsCount {
		return ""
	}
	path, _, _ := bytes.Cut(arguments[argumentsCount:], []byte{0})
	return string(path)
}
