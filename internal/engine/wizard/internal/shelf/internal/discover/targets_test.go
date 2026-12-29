package discover

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func TestTargets_AreTheOnesThatAreNamed(
	t *testing.T,
) {
	workdir := mocks.NewSandbox(t, "linux").Workdir(t, mocks.NsA)
	entries := []domain.ExposeEntry{
		{Name: "app", Path: "${INSTALL_PATH}/bin/app"},
		{Name: "found later", Path: domain.ExposeAuto},
		{Name: "elsewhere", Path: "../escape"},
	}

	assert.Equal(t, []string{filepath.Join(workdir, "bin", "app")}, Targets(models.Layout{}, workdir, entries))
	assert.Empty(t, Targets(models.Layout{}, filepath.Join(workdir, "missing"), entries))
}
