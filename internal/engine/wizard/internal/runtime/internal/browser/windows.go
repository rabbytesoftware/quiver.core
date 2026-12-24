//go:build windows

package browser

import (
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const (
	forProtocol = 0x1000
	executable  = 2
	scheme      = "https"
	verb        = "open"
)

var procAssociation = windows.NewLazySystemDLL("shlwapi.dll").NewProc("AssocQueryStringW")

type registered struct {
	program string
}

func findDefault() (person, bool) {
	program, err := programFor(scheme)
	if err != nil || isInterpreter(program) {
		return nil, false
	}
	return registered{program: filepath.Clean(program)}, true
}

func (r registered) isNamed(
	word string,
) bool {
	name := filepath.Base(r.program)
	return strings.EqualFold(word, name) || strings.EqualFold(word+filepath.Ext(name), name)
}

func (r registered) isIt(
	entry proclist.Entry,
) bool {
	return strings.EqualFold(filepath.Clean(entry.Path), r.program)
}

func (registered) isCalledLike(
	proclist.Entry,
) bool {
	return false
}

func programFor(
	scheme string,
) (string, error) {
	of, err := windows.UTF16PtrFromString(scheme)
	if err != nil {
		return "", fmt.Errorf("browser: %q: %w", scheme, err)
	}
	action, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return "", fmt.Errorf("browser: %q: %w", verb, err)
	}

	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	answer, _, _ := procAssociation.Call(
		forProtocol,
		executable,
		uintptr(unsafe.Pointer(of)),
		uintptr(unsafe.Pointer(action)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if answer != 0 {
		return "", fmt.Errorf("browser: nobody opens %s: 0x%x", scheme, answer)
	}
	return windows.UTF16ToString(buf), nil
}
