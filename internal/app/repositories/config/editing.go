package config

type Editing interface {
	Edit(
		change func(
			configured Data,
		) (next Data, isChanged bool),
	) error
}
