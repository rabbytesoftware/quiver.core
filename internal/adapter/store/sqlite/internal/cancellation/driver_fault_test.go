package cancellation

import "fmt"

type driverFault int

func (f driverFault) Error() string {
	return fmt.Sprintf("fault (%d)", int(f))
}

func (f driverFault) Code() int {
	return int(f)
}
