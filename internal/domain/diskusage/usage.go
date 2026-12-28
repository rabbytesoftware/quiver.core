package diskusage

import (
	"time"
)

type Usage struct {
	Bytes      int64     `json:"bytes"`
	Files      int       `json:"files"`
	MeasuredAt time.Time `json:"measured_at"`
}

func (u Usage) IsSameSize(
	other Usage,
) bool {
	return u.Bytes == other.Bytes && u.Files == other.Files
}
