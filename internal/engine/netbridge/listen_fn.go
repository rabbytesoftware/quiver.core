package netbridge

type listenFn func(
	family string,
	address string,
) error
