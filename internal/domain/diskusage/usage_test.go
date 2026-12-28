package diskusage_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func TestUsage_IsSameSize(
	t *testing.T,
) {
	usage := diskusage.Usage{Bytes: 10, Files: 2}
	testCases := []struct {
		name  string
		other diskusage.Usage
		want  bool
	}{
		{name: "measured later", other: diskusage.Usage{Bytes: 10, Files: 2, MeasuredAt: time.Unix(1, 0)}, want: true},
		{name: "other bytes", other: diskusage.Usage{Bytes: 11, Files: 2}},
		{name: "other files", other: diskusage.Usage{Bytes: 10, Files: 3}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, usage.IsSameSize(tc.other))
		})
	}
}
