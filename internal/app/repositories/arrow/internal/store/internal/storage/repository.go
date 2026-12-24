package storage

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	folderStart = "/"
	folderEnd   = "0"
)

func (s *storageService) FindRepository(
	ctx context.Context,
	repository string,
) ([]domain.Arrow, error) {
	var rows []arrowVersionRow
	err := s.db.WithContext(ctx).
		Where("namespace = ? OR (namespace > ? AND namespace < ?)", repository, repository+folderStart, repository+folderEnd).
		Order("namespace").
		Order("ref").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("storage: find repository: %w", err)
	}
	arrows := make([]domain.Arrow, 0, len(rows))
	for _, row := range rows {
		arrow, err := unmarshalArrow(row.Manifest)
		if err != nil {
			return nil, err
		}
		arrows = append(arrows, *arrow)
	}
	return arrows, nil
}
