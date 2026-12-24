package runner

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestPatienceOf_OnlyExecuteWaitsWithoutAnEnd(
	t *testing.T,
) {
	want := map[string]time.Duration{
		domain.MethodExecute:   0,
		domain.MethodInstall:   30 * time.Second,
		domain.MethodUpdate:    30 * time.Second,
		domain.MethodUninstall: 30 * time.Second,
		domain.MethodStop:      30 * time.Second,
		"backup":               30 * time.Second,
		"":                     30 * time.Second,
	}
	for method, patience := range want {
		assert.Equal(t, patience, patienceOf(method), method)
	}
}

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
