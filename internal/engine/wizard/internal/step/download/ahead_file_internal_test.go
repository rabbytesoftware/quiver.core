package download

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func TestFilesAhead_OneFileForEveryAddressAndAllItsPlaces(
	t *testing.T,
) {
	req := wizstep.Request{OSArch: domain.CurrentOS(), WorkDir: "/app", Holding: "/held"}
	steps := []domainstep.Step{
		domainstep.NewFetchStep("one", "https://x/tool", "one", "", "1m", false),
		domainstep.NewRunStep("run", "true", false, "", true),
		domainstep.NewFetchStep("two", "https://x/tool", "two", "", "", true),
		domainstep.NewFetchStep("other", "https://x/other", "other", "sum", "", false),
	}

	assert.Equal(t, []aheadFile{
		{
			held:         heldFile{folder: "/held", url: "https://x/tool"},
			destinations: []string{filepath.Join("/app", "one"), filepath.Join("/app", "two")},
			timeout:      time.Minute,
			required:     true,
		},
		{
			held:         heldFile{folder: "/held", url: "https://x/other", checksum: "sum"},
			destinations: []string{filepath.Join("/app", "other")},
		},
	}, filesAhead(req, steps))
}
