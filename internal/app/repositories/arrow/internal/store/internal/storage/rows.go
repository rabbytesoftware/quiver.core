package storage

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type arrowRow struct {
	Namespace string `gorm:"primaryKey;column:namespace"`
	domain.ArrowMeta
	Provenance    string `gorm:"column:provenance"`
	UserInstalled bool   `gorm:"column:user_installed"`
	UpdatedAt     int64  `gorm:"column:updated_at"`
}

func (arrowRow) TableName() string { return "catalog_arrows" }

type arrowVersionRow struct {
	Namespace          string `gorm:"primaryKey;column:namespace"`
	Ref                string `gorm:"primaryKey;column:ref"`
	InstalledAt        int64  `gorm:"column:installed_at"`
	LastUsedAt         int64  `gorm:"column:last_used_at"`
	LastVersionCheckAt int64  `gorm:"column:last_version_check_at"`
	UserInstalled      bool   `gorm:"column:user_installed"`
	Manifest           []byte `gorm:"column:manifest"`
	Extends            string `gorm:"column:extends;not null;default:'';index"`
	ExtensionType      string `gorm:"column:extension_type;not null;default:''"`
}

func (arrowVersionRow) TableName() string { return "catalog_arrow_versions" }

type arrowTagRow struct {
	Namespace string `gorm:"primaryKey;column:namespace"`
	Tag       string `gorm:"primaryKey;column:tag"`
}

func (arrowTagRow) TableName() string { return "catalog_arrow_tags" }

type arrowOSRow struct {
	Namespace string `gorm:"primaryKey;column:namespace"`
	Ref       string `gorm:"primaryKey;column:ref"`
	OS        string `gorm:"primaryKey;column:os"`
}

func (arrowOSRow) TableName() string { return "catalog_arrow_os" }
