package dto

import (
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/disk"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/method"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

type ArrowDetailDTO struct {
	Namespace       string                      `json:"namespace" yaml:"namespace"`
	Name            string                      `json:"name" yaml:"name"`
	Description     string                      `json:"description" yaml:"description"`
	License         string                      `json:"license" yaml:"license"`
	State           string                      `json:"state" yaml:"state"`
	Tags            []string                    `json:"tags" yaml:"tags"`
	InstalledAt     string                      `json:"installed_at,omitempty" yaml:"installed_at,omitempty"`
	LastUsedAt      string                      `json:"last_used_at,omitempty" yaml:"last_used_at,omitempty"`
	UserInstalled   bool                        `json:"user_installed" yaml:"user_installed"`
	SelectorKind    string                      `json:"selector_kind" yaml:"selector_kind" enums:"pin,channel,constraint,commit"`
	ResolvedRef     string                      `json:"resolved_ref" yaml:"resolved_ref"`
	InstalledCommit string                      `json:"installed_commit" yaml:"installed_commit"`
	Available       *AvailableDTO               `json:"available,omitempty" yaml:"available,omitempty"`
	Outdated        bool                        `json:"outdated" yaml:"outdated"`
	ActiveRun       *RunRecordDTO               `json:"active_run,omitempty" yaml:"active_run,omitempty"`
	LastReturn      *ReturnDTO                  `json:"last_return,omitempty" yaml:"last_return,omitempty"`
	Origin          string                      `json:"origin" yaml:"origin"`
	Inference       *InferenceDTO               `json:"inference,omitempty" yaml:"inference,omitempty"`
	Stars           *int                        `json:"stars,omitempty" yaml:"stars,omitempty"`
	Extends         string                      `json:"extends,omitempty" yaml:"extends,omitempty"`
	ExtensionType   string                      `json:"extension_type,omitempty" yaml:"extension_type,omitempty"`
	Accepts         []extension.AcceptedTypeDTO `json:"accepts,omitempty" yaml:"accepts,omitempty"`
	Parent          string                      `json:"parent,omitempty" yaml:"parent,omitempty"`
	Methods         []method.DTO                `json:"methods,omitzero" yaml:"methods,omitempty"`
	Usage           *disk.UsageDTO              `json:"usage,omitempty" yaml:"usage,omitempty"`
}

func ArrowDetailDTOFrom(
	a *models.ArrowDetailDTO,
) ArrowDetailDTO {
	return ArrowDetailDTO{
		Namespace:       string(a.Namespace),
		Name:            a.Name,
		Description:     a.Description,
		License:         a.License,
		State:           string(a.State),
		Tags:            a.Tags,
		InstalledAt:     timestampOf(a.InstalledAt),
		LastUsedAt:      timestampOf(a.LastUsedAt),
		UserInstalled:   a.UserInstalled,
		SelectorKind:    SelectorKindName(a.SelectorKind),
		ResolvedRef:     a.Resolved.Ref,
		InstalledCommit: a.Resolved.Commit,
		Available:       AvailableDTOFrom(a.Available),
		Outdated:        a.Outdated,
		ActiveRun:       RunRecordDTOFrom(a.ActiveRun),
		LastReturn:      ReturnDTOFrom(a.LastReturn),
		Origin:          a.Origin,
		Inference:       InferenceDTOFrom(a.Generator),
		Methods:         method.DTOsFrom(a.Methods),
		Stars:           a.Stars,
		Extends:         a.Extends.String(),
		ExtensionType:   a.ExtensionType,
		Accepts:         extension.AcceptedTypeDTOsFrom(a.Accepts),
		Usage:           disk.UsageDTOFrom(a.Usage),
		Parent:          string(a.Parent),
	}
}
