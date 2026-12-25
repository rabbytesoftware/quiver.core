package models

type ShutdownInfo struct {
	PID       int
	Exe       string
	Args      []string
	StartedBy string
}
