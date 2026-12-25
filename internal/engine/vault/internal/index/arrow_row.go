package index

import (
	"encoding/json"
	"fmt"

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
	Extends        string `gorm:"column:extends;not null;default:'';index"`
	ExtensionType  string `gorm:"column:extension_type;not null;default:''"`
	Accepts        []byte `gorm:"column:accepts"`
}

func (arrowIndexRow) TableName() string { return "vault_arrows" }

func (r *arrowIndexRow) setExtension(
	meta Meta,
) error {
	r.Extends = meta.Extends.String()
	r.ExtensionType = meta.ExtensionType
	if len(meta.Accepts) == 0 {
		return nil
	}
	accepts, err := json.Marshal(meta.Accepts)
	if err != nil {
		return fmt.Errorf("vault index: write the accepted types: %w", err)
	}
	r.Accepts = accepts
	return nil
}

func (r arrowIndexRow) accepts() (types []domain.ExtensionType, err error) {
	if len(r.Accepts) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(r.Accepts, &types); err != nil {
		return nil, fmt.Errorf("vault index: read the accepted types: %w", err)
	}
	return types, nil
}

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
