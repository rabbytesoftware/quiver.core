package index

import (
	"fmt"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const defaultSearchLimit = 25

func (i *Index) Search(
	q Query,
	now time.Time,
) ([]Row, error) {
	tokens := strings.Fields(q.Text)
	if len(tokens) == 0 {
		return []Row{}, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}

	sql, args := searchSQL(tokens, q, now)
	var scanned []arrowIndexRow
	if err := i.db.Raw(sql, args...).Scan(&scanned).Error; err != nil {
		return nil, fmt.Errorf("vault index: search: %w", err)
	}

	return i.hydrate(firstNamespaces(scanned, limit))
}

func (i *Index) hydrate(
	scanned []arrowIndexRow,
) ([]Row, error) {
	if len(scanned) == 0 {
		return []Row{}, nil
	}
	tags, err := i.tagsOf(scanned)
	if err != nil {
		return nil, err
	}
	oses, err := i.platformsOf(scanned)
	if err != nil {
		return nil, err
	}
	rows := make([]Row, 0, len(scanned))
	for _, s := range scanned {
		key := rowKey(s.Namespace, s.Ref)
		row, err := indexRowOf(s, tags[key], oses[key])
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (i *Index) tagsOf(
	scanned []arrowIndexRow,
) (map[string][]string, error) {
	where, args := keyPredicate(scanned)
	var rows []arrowTagRow
	if err := i.db.Where(where, args...).Order("tag").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("vault index: load tags: %w", err)
	}
	tags := make(map[string][]string, len(scanned))
	for _, r := range rows {
		key := rowKey(r.Namespace, r.Ref)
		tags[key] = append(tags[key], r.Tag)
	}
	return tags, nil
}

func (i *Index) platformsOf(
	scanned []arrowIndexRow,
) (map[string][]domain.OS, error) {
	where, args := keyPredicate(scanned)
	var rows []arrowOSRow
	if err := i.db.Where(where, args...).Order("os").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("vault index: load os: %w", err)
	}
	oses := make(map[string][]domain.OS, len(scanned))
	for _, r := range rows {
		key := rowKey(r.Namespace, r.Ref)
		oses[key] = append(oses[key], domain.OS(r.OS))
	}
	return oses, nil
}

func indexRowOf(
	s arrowIndexRow,
	tags []string,
	oses []domain.OS,
) (Row, error) {
	accepts, err := s.accepts()
	if err != nil {
		return Row{}, err
	}
	arrow := s.ArrowMeta
	arrow.Tags = tags
	arrow.Generator = s.generator()
	return Row{
		Namespace: domain.Namespace(s.Namespace),
		Ref:       s.Ref,
		SeenAt:    time.Unix(s.SeenAt, 0).UTC(),
		Meta: Meta{
			Arrow:         arrow,
			OS:            oses,
			Stars:         s.Stars,
			Source:        s.Source,
			Branch:        s.Branch,
			Extends:       domain.Namespace(s.Extends),
			ExtensionType: s.ExtensionType,
			Accepts:       accepts,
		},
	}, nil
}

func rowKey(
	bare string,
	ref string,
) string {
	return bare + "@" + ref
}

func keyPredicate(
	scanned []arrowIndexRow,
) (string, []any) {
	tuples := make([]string, 0, len(scanned))
	args := make([]any, 0, len(scanned)*2)
	for _, s := range scanned {
		tuples = append(tuples, "(?, ?)")
		args = append(args, s.Namespace, s.Ref)
	}
	return "(namespace, ref) IN (VALUES " + strings.Join(tuples, ", ") + ")", args
}
