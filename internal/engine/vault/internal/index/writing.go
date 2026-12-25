package index

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (i *Index) Upsert(
	ns domain.Namespace,
	filename string,
	meta Meta,
	now time.Time,
	ttl time.Duration,
) error {
	row := arrowIndexRow{
		Namespace:   ns.BareNamespace().String(),
		Ref:         ns.Ref(),
		ArrowMeta:   meta.Arrow,
		Stars:       meta.Stars,
		Source:      meta.Source,
		Filename:    filename,
		Branch:      meta.Branch,
		SeenAt:      now.Unix(),
		RowExpireAt: now.Add(ttl).Unix(),
	}
	row.setGenerator(meta.Arrow.Generator)
	if err := row.setExtension(meta); err != nil {
		return err
	}

	return i.db.Transaction(func(tx *gorm.DB) error {
		return replaceRow(tx, row, meta, now)
	})
}

func replaceRow(
	tx *gorm.DB,
	row arrowIndexRow,
	meta Meta,
	now time.Time,
) error {
	if err := keepLearnedStars(tx, &row, now); err != nil {
		return err
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "namespace"}, {Name: "ref"}},
		UpdateAll: true,
	}).Create(&row).Error; err != nil {
		return fmt.Errorf("vault index: upsert row: %w", err)
	}

	if err := replaceChildRows(tx, row.Namespace, row.Ref, meta); err != nil {
		return err
	}
	return replaceFTS(tx, row.Namespace, row.Ref, meta)
}

func keepLearnedStars(
	tx *gorm.DB,
	row *arrowIndexRow,
	now time.Time,
) error {
	if row.Stars > 0 {
		return nil
	}
	learned, err := latestStars(tx, row.Namespace, now)
	if err != nil {
		return err
	}
	row.Stars = learned
	return nil
}

func latestStars(
	db *gorm.DB,
	bare string,
	now time.Time,
) (stars int, err error) {
	err = db.Model(&arrowIndexRow{}).
		Select("stars").
		Where("namespace = ? AND stars > 0 AND row_expire_at > ?", bare, now.Unix()).
		Order("seen_at DESC, ref").
		Limit(1).
		Scan(&stars).Error
	if err != nil {
		return 0, fmt.Errorf("vault index: latest stars: %w", err)
	}
	return stars, nil
}

func (i *Index) FindStars(
	ns domain.Namespace,
	now time.Time,
) (*int, error) {
	stars, err := latestStars(i.db, ns.GetQUID(), now)
	if err != nil || stars == 0 {
		return nil, err
	}
	return &stars, nil
}

func replaceChildRows(
	tx *gorm.DB,
	bare string,
	ref string,
	meta Meta,
) error {
	if err := tx.Where("namespace = ? AND ref = ?", bare, ref).
		Delete(&arrowTagRow{}).Error; err != nil {
		return fmt.Errorf("vault index: clear tags: %w", err)
	}
	for _, tag := range dedupeTags(meta.Arrow.Tags) {
		if err := tx.Create(&arrowTagRow{Namespace: bare, Ref: ref, Tag: tag}).Error; err != nil {
			return fmt.Errorf("vault index: write tag: %w", err)
		}
	}

	if err := tx.Where("namespace = ? AND ref = ?", bare, ref).
		Delete(&arrowOSRow{}).Error; err != nil {
		return fmt.Errorf("vault index: clear os: %w", err)
	}
	for _, os := range meta.OS {
		if err := tx.Create(&arrowOSRow{Namespace: bare, Ref: ref, OS: string(os)}).Error; err != nil {
			return fmt.Errorf("vault index: write os: %w", err)
		}
	}
	return nil
}

func replaceFTS(
	tx *gorm.DB,
	bare string,
	ref string,
	meta Meta,
) error {
	if err := tx.Exec(
		`DELETE FROM vault_arrows_fts WHERE namespace = ? AND ref = ?`,
		bare, ref,
	).Error; err != nil {
		return fmt.Errorf("vault index: clear fts: %w", err)
	}
	if err := tx.Exec(
		`INSERT INTO vault_arrows_fts (namespace, ref, name, description, tags)
		 VALUES (?, ?, ?, ?, ?)`,
		bare, ref, meta.Arrow.Name, meta.Arrow.Description,
		strings.Join(dedupeTags(meta.Arrow.Tags), " "),
	).Error; err != nil {
		return fmt.Errorf("vault index: write fts: %w", err)
	}
	return nil
}

func dedupeTags(
	tags []string,
) []string {
	seen := make(map[string]struct{}, len(tags))
	unique := make([]string, 0, len(tags))
	for _, tag := range tags {
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		unique = append(unique, tag)
	}
	return unique
}
