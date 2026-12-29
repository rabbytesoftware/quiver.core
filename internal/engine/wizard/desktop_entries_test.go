package wizard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestDesktopOf_IsWhatThePlanWillPlace(
	t *testing.T,
) {
	steps := []domainstep.Step{
		domainstep.NewRunStep("install", "echo", false, "", true),
		domainstep.NewExposeStep(string(domain.ExposeKindDesktop), "App", "app.exe"),
		domainstep.NewExposeStep(string(domain.ExposeKindCLI), "app", "app"),
	}

	assert.Equal(t, []domain.ExposeEntry{{Name: "App", Path: "app.exe"}}, desktopOf(steps))
	assert.Empty(t, desktopOf(steps[:1]))
}
