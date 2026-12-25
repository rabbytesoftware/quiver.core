package store

import (
	"fmt"

	"gorm.io/gorm"
)

const rowsAtOnce = 100

func keyByVersion(
	db *gorm.DB,
) error {
	if !db.Migrator().HasTable(&DepEdgeRow{}) {
		return nil
	}
	keyed, err := isKeyedByVersion(db)
	if err != nil || keyed {
		return err
	}
	return db.Transaction(rebuildTable)
}

func isKeyedByVersion(
	db *gorm.DB,
) (bool, error) {
	columns, err := db.Migrator().ColumnTypes(&DepEdgeRow{})
	if err != nil {
		return false, fmt.Errorf("read columns: %w", err)
	}
	for _, column := range columns {
		if column.Name() != "to_version" {
			continue
		}
		isKey, _ := column.PrimaryKey()
		return isKey, nil
	}
	return false, nil
}

func rebuildTable(
	tx *gorm.DB,
) error {
	rows := []DepEdgeRow{}
	if err := tx.Find(&rows).Error; err != nil {
		return fmt.Errorf("read rows: %w", err)
	}
	if err := tx.Migrator().DropTable(&DepEdgeRow{}); err != nil {
		return fmt.Errorf("drop table: %w", err)
	}
	if err := tx.Migrator().CreateTable(&DepEdgeRow{}); err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	if err := tx.CreateInBatches(&rows, rowsAtOnce).Error; err != nil {
		return fmt.Errorf("write rows: %w", err)
	}
	return nil
}
