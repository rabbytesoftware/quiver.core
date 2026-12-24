package disk

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type UsageDTO struct {
	Bytes      int64     `json:"bytes" yaml:"bytes"`
	Files      int       `json:"files" yaml:"files"`
	MeasuredAt time.Time `json:"measured_at" yaml:"measured_at"`
}

func UsageDTOFrom(
	usage *diskusage.Usage,
) *UsageDTO {
	if usage == nil {
		return nil
	}
	return &UsageDTO{
		Bytes:      usage.Bytes,
		Files:      usage.Files,
		MeasuredAt: usage.MeasuredAt,
	}
}
