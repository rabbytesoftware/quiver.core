package v0

import "github.com/rabbytesoftware/quiver.core/internal/domain"

func toExtends(
	extends *extendsV0,
) *domain.Extends {
	if extends == nil {
		return nil
	}
	return &domain.Extends{Arrow: domain.Namespace(extends.Arrow), Type: extends.Type}
}
