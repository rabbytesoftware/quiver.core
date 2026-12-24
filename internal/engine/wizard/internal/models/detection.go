package models

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Detection struct {
	Namespace domain.Namespace
	Process   domainRuntime.ProcessID
}
