package deps

import "github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/kin"

type Graph interface {
	kin.Plans
	kin.Needs
}
