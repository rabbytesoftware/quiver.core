package config

type Output struct {
	MaxBytes int64 `yaml:"max_bytes" json:"max_bytes" validate:"min=2"`
}

func GetOutput() Output {
	return Get().Config.Output
}
