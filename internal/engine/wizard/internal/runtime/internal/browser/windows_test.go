//go:build windows

package browser

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func TestProgramFor_SomebodyOpensPages(
	t *testing.T,
) {
	program, err := programFor(scheme)
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(program), program)

	_, err = programFor("quiver-nobody-opens-this")
	assert.ErrorContains(t, err, "nobody opens")
	_, err = programFor("\x00")
	assert.Error(t, err)
}

func TestRegistered_IsThePathWhateverItsCase(
	t *testing.T,
) {
	theirs := registered{program: `C:\Program Files\Browser\browser.exe`}

	assert.True(t, theirs.isIt(proclist.Entry{Path: `c:\program files\browser\BROWSER.EXE`}))
	assert.False(t, theirs.isIt(proclist.Entry{Path: `C:\Games\browser.exe`}))
	assert.False(t, theirs.isCalledLike(proclist.Entry{Path: `C:\Games\browser.exe`}))
}

func TestRegistered_IsNamedByItsFileAlone(
	t *testing.T,
) {
	theirs := registered{program: `C:\Program Files\Browser\browser.exe`}

	assert.True(t, theirs.isNamed("browser"))
	assert.True(t, theirs.isNamed("Browser.EXE"))
	assert.False(t, theirs.isNamed("https://browser.example"))
	assert.False(t, theirs.isNamed(`C:\Games\browser.exe`))
	assert.False(t, theirs.isNamed(""))
}
