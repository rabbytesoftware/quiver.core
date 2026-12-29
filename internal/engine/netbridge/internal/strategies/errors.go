package strategies

import "errors"

var (
	ErrInDoubt       = errors.New("the router may have opened the port")
	ErrNoIGD         = errors.New("upnp: no internet gateway device found")
	ErrOnlyPermanent = errors.New("upnp: the router only opens ports for good, and Quiver only asks for a limited time")
	ErrOtherPort     = errors.New("nat-pmp: the router opened another port")
	ErrNoTime        = errors.New("nat-pmp: the router opened the port for no time")
)
