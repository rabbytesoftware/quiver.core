package models

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type RunRequest struct {
	ID        string
	Stops     string
	Beside    string
	Namespace domain.Namespace
	Method    string
	Variables map[string]string
	Steps     []step.Step
	WorkDir   string
	PID       int
	StartedAt string

	Secrets    []string
	OutputPath string
}

const NewestOutput = -1

type OutputQuery struct {
	Namespace domain.Namespace
	Method    string
	Since     int64
	Wait      bool
}
