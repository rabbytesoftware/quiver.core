package models

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type RunRequest struct {
	ID        string
	Namespace domain.Namespace
	Method    string
	Variables map[string]string
	Steps     []step.Step
	WorkDir   string
	Process   domainRuntime.Process
	Recorded  time.Time
	Stops     string
	Beside    bool
	Output    Output
	Holding   string
}
