package method

import "github.com/rabbytesoftware/quiver.core/internal/domain/consent"

type ConsentPermissionDTO struct {
	Type  string   `json:"type" yaml:"type" enums:"internet"`
	Arrow string   `json:"arrow" yaml:"arrow"`
	Ports []string `json:"ports" yaml:"ports"`
}

func consentPermissionFrom(
	permission consent.Permission,
) ConsentPermissionDTO {
	return ConsentPermissionDTO{
		Type:  string(permission.Type),
		Arrow: permission.Arrow,
		Ports: permission.Ports,
	}
}
