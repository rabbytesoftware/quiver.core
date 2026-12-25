package browser

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func TestNobody_IsNoProgram(
	t *testing.T,
) {
	entry := proclist.Entry{Name: "firefox", Path: "/usr/bin/firefox"}

	assert.False(t, nobody{}.isNamed("firefox"))
	assert.False(t, nobody{}.isIt(entry))
	assert.False(t, nobody{}.isCalledLike(entry))
}
