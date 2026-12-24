package transcript

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Key struct {
	Owner  domain.Namespace
	Method string
	Run    string
}

func (k Key) slot() Key {
	return Key{Owner: k.Owner, Method: k.Method}
}
