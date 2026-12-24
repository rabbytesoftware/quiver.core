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
) []string {
	folders := make([]string, 0, len(target.Tools)+len(target.Services))
	if v.vault == nil {
		return folders
	}
	for _, edge := range slices.Concat(target.Tools, target.Services) {
		folder, err := v.folderOf(ctx, edge.Namespace)
		if err != nil {
			slog.WarnContext(ctx, "resolve variables: folder of a dependency not known", "dep", edge.Namespace, "err", err)
			continue
		}
		folders = append(folders, folder)
	}
	return folders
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
