package diskusage

import (
	"time"
)

type Usage struct {
	Bytes      int64     `json:"bytes"`
	Files      int       `json:"files"`
	MeasuredAt time.Time `json:"measured_at"`
}
