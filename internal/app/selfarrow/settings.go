package selfarrow

import "github.com/rabbytesoftware/quiver.core/internal/core/config"

type Settings interface {
	Edit(
		change func(
			configured config.ConfigData,
		) (next config.ConfigData, isChanged bool),
	) error
}
