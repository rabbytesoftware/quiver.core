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
	steps := &runner{patience: time.Minute}

	assert.Zero(t, steps.patienceOf(domain.MethodExecute))
	for _, method := range []string{domain.MethodInstall, domain.MethodUpdate, domain.MethodUninstall, domain.MethodStop, "backup", ""} {
		assert.Equal(t, time.Minute, steps.patienceOf(method), method)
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
