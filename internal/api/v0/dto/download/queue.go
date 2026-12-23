package download

type QueueDTO struct {
	Paused bool     `json:"paused" yaml:"paused"`
	Jobs   []JobDTO `json:"jobs" yaml:"jobs"`
}
