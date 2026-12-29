package netbridge

type PortOrder struct {
	Owner     string
	Declared  []PortDef
	Needed    []string
	InUse     []string
	IsRunning bool
	Chosen    map[string]string
	Stored    map[string]string
}
