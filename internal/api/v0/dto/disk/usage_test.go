package disk_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/disk"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func TestUsageDTOFrom_Data_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/usage.json", *disk.UsageDTOFrom(&diskusage.Usage{
		Bytes: 412345678, Files: 1204, MeasuredAt: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC),
	}))
}

func TestUsageDTOFrom_NeverMeasured(
	t *testing.T,
) {
	assert.Nil(t, disk.UsageDTOFrom(nil))
}
