package deps

import "github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation"

type Dropping interface {
	installation.Dropping

	Arm()
}
