package disk

import "time"

type UsageDTO struct {
	Bytes      int64     `json:"bytes" yaml:"bytes"`
	Files      int       `json:"files" yaml:"files"`
	MeasuredAt time.Time `json:"measured_at" yaml:"measured_at"`
}
