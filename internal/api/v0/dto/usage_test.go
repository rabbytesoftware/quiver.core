package dto_test

import (
	"testing"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func TestUsageDTO_Data_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/usage.json", dto.UsageDTO{
		Bytes: 412345678, Files: 1204, MeasuredAt: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC),
	})
}
