//go:build darwin || linux

package process

import (
	"os"
	"strings"
	"syscall"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

const (
	posixShell  = "sh"
	lineFollows = "-c"

	lineOfAShell = 2
)

func isShellLine(
	args []string,
) bool {
	return len(args) > lineOfAShell && args[0] == posixShell && args[1] == lineFollows
}

func argsOf(
	config *models.Config,
) []string {
	if !config.ShellWrap {
		return config.Command
	}
	return []string{posixShell, lineFollows, strings.Join(config.Command, " ")}
}

func attributesOf(
	_ *models.Config,
) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func endAlone(
	first *os.Process,
) error {
	return first.Kill()
}
