package repositories

import (
	"time"

	"github.com/char2cs/asynx"

	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func arrowOptions(
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	os domain.OS,
	versionCheckInterval *time.Duration,
) []repoarrow.Option {
	opts := []repoarrow.Option{
		repoarrow.WithVersionOutdatedSync(runtime.SetVersionOutdated(axRuntime)),
	}
	if versionCheckInterval != nil {
		opts = append(opts, repoarrow.WithVersionCheckInterval(*versionCheckInterval))
	}

	return append(opts, preinstalledDetection(w, axRuntime, os)...)
}
