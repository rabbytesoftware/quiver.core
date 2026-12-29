package netbridge

import "fmt"

type InvalidNumberError struct {
	Name  string
	Value string
}

func (e *InvalidNumberError) Error() string {
	return fmt.Sprintf("%s must be a port number from %d to %d, not %q", e.Name, MinPort, MaxPort, e.Value)
}
