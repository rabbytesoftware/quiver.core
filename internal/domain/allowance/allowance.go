package allowance

type Allowance string

const (
	Ports        Allowance = "ports"
	Dependencies Allowance = "dependencies"
)

func (a Allowance) IsValid() bool {
	return a == Ports || a == Dependencies
}
