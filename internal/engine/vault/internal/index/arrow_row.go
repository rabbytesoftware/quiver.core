package index

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

type arrowIndexRow struct {
	Namespace string `gorm:"primaryKey;column:namespace"`
	Ref       string `gorm:"primaryKey;column:ref"`
	domain.ArrowMeta
	Stars          int    `gorm:"column:stars"`
	Source         string `gorm:"column:source"`
	Filename       string `gorm:"column:filename"`
	Branch         string `gorm:"column:branch"`
	SeenAt         int64  `gorm:"column:seen_at"`
	RowExpireAt    int64  `gorm:"column:row_expire_at"`
	Generator      string `gorm:"column:generator"`
	Confidence     string `gorm:"column:confidence"`
	HostConfidence string `gorm:"column:host_confidence"`
}

func (arrowIndexRow) TableName() string { return "vault_arrows" }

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
