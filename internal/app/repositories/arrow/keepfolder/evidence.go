package keepfolder

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type evidence struct {
	used    []domain.Namespace
	unknown []domain.Namespace
}

func (e *evidence) add(
	ctx context.Context,
	version models.VersionView,
	rows []domain.Namespace,
	runs Runs,
) {
	ran, err := hasRun(ctx, version, runs)
	if err != nil {
		slog.WarnContext(ctx, "folders of the catalog: what ran of a version", "ns", version.Namespace, "err", err)
		e.unknown = append(e.unknown, version.Namespace)
		return
	}
	wasAddedAlone := version.Metadata.UserInstalled && !isInsideAnother(version.Namespace, rows)
	if !ran && !wasAddedAlone {
		return
	}
	e.used = append(e.used, version.Namespace)
}

func hasRun(
	ctx context.Context,
	version models.VersionView,
	runs Runs,
) (bool, error) {
	if !version.Metadata.LastUsedAt.IsZero() {
		return true, nil
	}
	run, err := runs.GetRuntime(ctx, version.Namespace)
	if err != nil {
		return false, err
	}
	if run == nil {
		return !version.Metadata.InstalledAt.IsZero(), nil
	}
	return !isOnlyFoundInstalled(run), nil
}

func isOnlyFoundInstalled(
	run *domainRuntime.ArrowRuntime,
) bool {
	isInstalled := run.State == domain.ArrowStateReady || run.State == domain.ArrowStateOutdated
	return isInstalled && run.Execution == nil && run.LastReturn == nil
}

func isInsideAnother(
	ns domain.Namespace,
	rows []domain.Namespace,
) bool {
	name := strings.ToLower(ns.String())
	return slices.ContainsFunc(rows, func(row domain.Namespace) bool {
		return strings.HasPrefix(name, strings.ToLower(row.String())+"/")
	})
}
