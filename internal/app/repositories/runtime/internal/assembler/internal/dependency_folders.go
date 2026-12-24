package assemblerinternal

import (
	"context"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (v *variables) DependencyFolders(
	ctx context.Context,
	target domain.Target,
) map[string]domain.Namespace {
	folders := make(map[string]domain.Namespace, len(target.Tools)+len(target.Services))
	if v.vault == nil {
		return folders
	}
	for _, edge := range slices.Concat(target.Tools, target.Services) {
		folder, isKnown := v.knownFolderOf(ctx, edge.Namespace)
		if !isKnown {
			continue
		}
		folders[folder] = edge.Namespace
	}
	return folders
}

func (v *variables) knownFolderOf(
	ctx context.Context,
	declared domain.Namespace,
) (string, bool) {
	folder, err := v.folderOf(ctx, declared)
	if err != nil {
		slog.WarnContext(ctx, "resolve variables: folder of a dependency not known", "dep", declared, "err", err)
	}
	return folder, err == nil
}

func (v *variables) folderOf(
	ctx context.Context,
	declared domain.Namespace,
) (string, error) {
	dependency, err := v.getDepArrow(ctx, declared)
	if err != nil {
		return "", err
	}
	return v.vault.WorkDirPath(dependency.Namespace)
}
