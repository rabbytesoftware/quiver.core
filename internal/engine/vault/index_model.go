package vault

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

// IndexMeta is the searchable metadata a caller supplies alongside a manifest.
// Vault cannot parse manifests itself, so this must come from whoever already did.
type IndexMeta struct {
	Arrow  domain.ArrowMeta
	OS     []domain.OS
	Stars  int
	Source string
	Branch string
}

// IndexRow is one cached namespace@ref as returned by a search.
type IndexRow struct {
	Namespace domain.Namespace
	Ref       string
	Meta      IndexMeta
	SeenAt    time.Time
}

// IndexQuery selects rows by free text, optionally constrained to a platform.
type IndexQuery struct {
	Text  string
	OS    domain.OS
	Limit int
}

// arrowIndexRow is one cached namespace@ref. The embedded ArrowMeta supplies
// name, description, license, url, icon and banner, so the row states only what
// the index adds on top of the manifest metadata.
type arrowIndexRow struct {
	Namespace string `gorm:"primaryKey;column:namespace"`
	Ref       string `gorm:"primaryKey;column:ref"`
	domain.ArrowMeta
	Stars       int    `gorm:"column:stars"`
	Source      string `gorm:"column:source"`
	Filename    string `gorm:"column:filename"`
	Branch      string `gorm:"column:branch"`
	SeenAt      int64  `gorm:"column:seen_at"`
	RowExpireAt int64  `gorm:"column:row_expire_at"`
	Generator   string `gorm:"column:generator"`
	Confidence  string `gorm:"column:confidence"`

	HostConfidence string `gorm:"column:host_confidence"`
}

func (arrowIndexRow) TableName() string { return "vault_arrows" }

type arrowTagRow struct {
	Namespace string `gorm:"primaryKey;column:namespace"`
	Ref       string `gorm:"primaryKey;column:ref"`
	Tag       string `gorm:"primaryKey;column:tag"`
}

func (arrowTagRow) TableName() string { return "vault_arrow_tags" }

type arrowOSRow struct {
	Namespace string `gorm:"primaryKey;column:namespace"`
	Ref       string `gorm:"primaryKey;column:ref"`
	OS        string `gorm:"primaryKey;column:os"`
}

func (arrowOSRow) TableName() string { return "vault_arrow_os" }

func (r *arrowIndexRow) setGenerator(
	g *domain.ArrowGenerator,
) {
	if g == nil {
		return
	}
	r.Generator = g.Name
	r.Confidence = g.Confidence
	r.HostConfidence = g.Platforms[domain.CurrentOS()].Confidence
}

func (r arrowIndexRow) generator() *domain.ArrowGenerator {
	if r.Generator == "" && r.Confidence == "" {
		return nil
	}
	return &domain.ArrowGenerator{
		Name:       r.Generator,
		Confidence: r.Confidence,
		Platforms:  r.hostAssessment(),
	}
}

func (r arrowIndexRow) hostAssessment() map[domain.OS]assessment.Assessment {
	if r.HostConfidence == "" {
		return nil
	}
	return map[domain.OS]assessment.Assessment{
		domain.CurrentOS(): {Confidence: r.HostConfidence},
	}
}
