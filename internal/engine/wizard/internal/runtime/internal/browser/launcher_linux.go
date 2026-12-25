//go:build linux

package browser

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

const (
	entryPart = "Desktop Entry"
	script    = "#!"
	setting   = "env"
)

type launcher struct {
	file    string
	id      string
	scope   string
	program string
	wrapper string
}

func newLauncher(
	file string,
) (launcher, bool) {
	entry := readKeyFile(file, entryPart)
	if id := entry["X-Flatpak"]; id != "" {
		return launcher{file: file, id: id, scope: "app-flatpak-" + unitName(id) + "-"}, true
	}
	if name := entry["X-SnapInstanceName"]; name != "" {
		return launcher{file: file, id: name, scope: "snap." + name + "."}, true
	}

	program, isFound := command.Program(startedBy(entry["Exec"]))
	if !isFound {
		return launcher{}, false
	}
	if isInterpreter(program) {
		return launcher{file: file}, true
	}
	if isScript(program) {
		return launcher{file: file, program: program, wrapper: program}, true
	}
	return launcher{file: file, program: program}, true
}

func startedBy(
	line string,
) string {
	word, rest := command.First(line)
	for word == setting || isAssignment(word) {
		word, rest = command.First(rest)
	}
	return word
}

func isAssignment(
	word string,
) bool {
	name, _, isAssigned := strings.Cut(word, "=")
	return isAssigned && !strings.Contains(name, "/")
}

func isScript(
	path string,
) bool {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()

	start := make([]byte, len(script))
	_, err = io.ReadFull(file, start)
	return err == nil && string(start) == script
}

func unitName(
	id string,
) string {
	var name strings.Builder
	for _, b := range []byte(id) {
		name.WriteString(escaped(b))
	}
	return name.String()
}

func escaped(
	b byte,
) string {
	if isPlain(b) {
		return string(rune(b))
	}
	return fmt.Sprintf(`\x%02x`, b)
}

func isPlain(
	b byte,
) bool {
	isLetter := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
	return isLetter || (b >= '0' && b <= '9') || strings.IndexByte(":_.", b) >= 0
}
