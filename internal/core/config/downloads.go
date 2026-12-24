package config

type Downloads struct {
	History          int    `yaml:"history"           json:"history"           validate:"min=1"`
	ProgressInterval string `yaml:"progress_interval" json:"progress_interval" validate:"duration"`
}

func GetDownloads() Downloads {
	return Get().Config.Downloads
}
