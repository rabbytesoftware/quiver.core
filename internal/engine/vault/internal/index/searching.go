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

	sql, args := searchSQL(tokens, q.OS, now)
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

	where, args := keyPredicate(scanned)

	var tagRows []arrowTagRow
	if err := i.db.Where(where, args...).Order("tag").Find(&tagRows).Error; err != nil {
		return nil, fmt.Errorf("vault index: load tags: %w", err)
	}
	tags := make(map[string][]string, len(scanned))
	for _, r := range tagRows {
		k := rowKey(r.Namespace, r.Ref)
		tags[k] = append(tags[k], r.Tag)
	}

	var osRows []arrowOSRow
	if err := i.db.Where(where, args...).Order("os").Find(&osRows).Error; err != nil {
		return nil, fmt.Errorf("vault index: load os: %w", err)
	}
	oses := make(map[string][]domain.OS, len(scanned))
	for _, r := range osRows {
		k := rowKey(r.Namespace, r.Ref)
		oses[k] = append(oses[k], domain.OS(r.OS))
	}

	rows := make([]Row, 0, len(scanned))
	for _, s := range scanned {
		k := rowKey(s.Namespace, s.Ref)
		arrow := s.ArrowMeta
		arrow.Tags = tags[k]
		arrow.Generator = s.generator()

		rows = append(rows, Row{
			Namespace: domain.Namespace(s.Namespace),
			Ref:       s.Ref,
			SeenAt:    time.Unix(s.SeenAt, 0).UTC(),
			Meta: Meta{
				Arrow:  arrow,
				OS:     oses[k],
				Stars:  s.Stars,
				Source: s.Source,
				Branch: s.Branch,
			},
		})
	}
	return rows, nil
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
