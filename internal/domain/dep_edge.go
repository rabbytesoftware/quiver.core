package domain

type DepType string

const (
	ToolDep    DepType = "tool"
	ServiceDep DepType = "service"
)

type DependencyEdge struct {
	Namespace  Namespace
	Constraint string
	Type       DepType
}

func (e DependencyEdge) Identity() Namespace {
	bare := e.Namespace.BareNamespace()
	selector := e.Selector()
	if selector == "" {
		return bare
	}
	return bare.WithRef(selector)
}

func (e DependencyEdge) Selector() string {
	if e.Constraint != "" {
		return e.Constraint
	}
	return e.Namespace.Ref()
}
