package models

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type RunRequest struct {
	Namespace domain.Namespace
	Method    string
	Variables map[string]string
	Steps     []step.Step
	WorkDir   string
	PID       int
	StartedAt string

	OutputPath string
}

type OutputQuery struct {
	Namespace domain.Namespace
	Method    string
	Since     int64
	Wait      bool
	Secrets   []string
}
