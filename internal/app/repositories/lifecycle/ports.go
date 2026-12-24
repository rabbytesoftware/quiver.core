package lifecycle

import "github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"

type Ports interface {
	retarget.Ports
}
