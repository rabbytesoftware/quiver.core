package netbridge

type listenFn func(family, address string) error
