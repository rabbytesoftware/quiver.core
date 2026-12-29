package domain

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

const (
	ArrowOriginDeclared = "declared"
	ArrowOriginInferred = "inferred"
)

type ArrowGenerator struct {
	Name            string                       `yaml:"name"       json:"name"`
	Confidence      string                       `yaml:"confidence" json:"confidence"`
	Warnings        []string                     `yaml:"warnings"   json:"warnings,omitempty"`
	Platforms       map[OS]assessment.Assessment `yaml:"platforms" json:"platforms,omitempty"`
	GeneralWarnings []string                     `yaml:"general_warnings" json:"general_warnings,omitempty"`
}
