package storage

import (
	"fmt"
	"strings"

	gormdb "gorm.io/gorm"
)

const (
	defaultSearchLimit = 25

	matchText = `
		SELECT a.namespace, a.name, a.description, a.license, a.url, a.icon,
		       a.banner, a.provenance, a.user_installed, a.updated_at
		FROM catalog_arrows_fts f
		JOIN catalog_arrows a ON a.namespace = f.namespace
		WHERE catalog_arrows_fts MATCH ?`
	supportsOS = ` AND EXISTS (
			SELECT 1 FROM catalog_arrow_os o
			WHERE o.namespace = a.namespace AND o.os = ?
		)`
	extendsArrow = ` AND EXISTS (
			SELECT 1 FROM catalog_arrow_versions v
			WHERE v.namespace = a.namespace AND v.extends = ? AND (? = '' OR v.extension_type = ?)
		)`
	bestFirst = ` ORDER BY bm25(catalog_arrows_fts, 0.0, 10.0, 2.0, 5.0) LIMIT ?`
)

func searchParents(
	db *gormdb.DB,
	q Query,
) ([]arrowRow, error) {
	text := strings.TrimSpace(q.Text)
	if text == "" {
		return nil, nil
	}

	sql := matchText
	args := []any{ftsPhrase(text)}
	if q.OS != "" {
		sql += supportsOS
		args = append(args, string(q.OS))
	}
	if q.Extends != "" {
		sql += extendsArrow
		args = append(args, q.Extends.String(), q.ExtensionType, q.ExtensionType)
	}
	sql += bestFirst
	args = append(args, limitOf(q))

	var parents []arrowRow
	if err := db.Raw(sql, args...).Scan(&parents).Error; err != nil {
		return nil, fmt.Errorf("storage: search: %w", err)
	}
	return parents, nil
}

func limitOf(
	q Query,
) int {
	if q.Limit <= 0 {
		return defaultSearchLimit
	}
	return q.Limit
}

func ftsPhrase(
	text string,
) string {
	return `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
}

func namespacesOf(
	parents []arrowRow,
) []string {
	keys := make([]string, 0, len(parents))
	for _, parent := range parents {
		keys = append(keys, parent.Namespace)
	}
	return keys
}
