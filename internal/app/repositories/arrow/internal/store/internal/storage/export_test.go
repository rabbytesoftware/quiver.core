package storage

import gormdb "gorm.io/gorm"

func NewSchema(
	db *gormdb.DB,
) error {
	return newSchema(db)
}
