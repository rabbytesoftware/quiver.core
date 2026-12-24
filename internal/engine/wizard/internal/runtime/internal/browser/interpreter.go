package browser

import (
	"path/filepath"
	"slices"
	"strings"
)

var interpreters = []string{
	"ash", "bash", "bun", "busybox", "cmd", "csh", "cscript", "dash", "deno", "dotnet", "electron", "env", "fish",
	"gjs", "gjs-console", "java", "javaw", "ksh", "lua", "luajit", "mksh", "mono", "node", "nodejs", "perl", "php",
	"powershell", "pwsh", "pypy", "python", "pythonw", "ruby", "rundll32", "sh", "tclsh", "tcsh", "toybox", "wine",
	"wish", "wscript", "zsh",
}

func isInterpreter(
	program string,
) bool {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(program)), ".exe")
	return slices.Contains(interpreters, name) || slices.Contains(interpreters, strings.TrimRight(name, "-.0123456789"))
}
