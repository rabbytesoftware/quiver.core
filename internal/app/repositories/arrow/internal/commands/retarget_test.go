package commands_test

import (
	"reflect"
	"testing"
	"time"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func stableArrow() domain.Arrow {
	return domain.Arrow{
		Namespace:      "github.com/u/r@stable",
		ArrowMeta:      domain.ArrowMeta{Name: "Stable"},
		Variables:      []domain.Variable{{Name: "OLD"}},
		Netbridge:      []netbridge.PortDef{{Name: "old"}},
		Targets:        map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}},
		Extends:        &domain.Extends{Arrow: "github.com/u/server", Type: "map"},
		Extensions:     []domain.ExtensionType{{Key: "old"}},
		Readme:         "the old one",
		InstalledAt:    time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		UserInstalled:  true,
		Dropped:        true,
		Brought:        true,
		LastUsedAt:     time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC),
		SelectorKind:   domain.SelectorChannel,
		Resolved:       domain.Resolved{Ref: "v1", Commit: "c1", Fingerprint: "c1"},
		Available:      &domain.Available{Ref: "v2", Commit: "c2"},
		Stars:          new(120),
		StarsCheckedAt: time.Date(2026, 5, 6, 0, 0, 0, 0, time.UTC),
		Usage:          &diskusage.Usage{Bytes: 7, Files: 1},
		AppPlaced:      new(true),
		SwitchedFrom:   "github.com/u/r@beta",
	}
}

func nightlyArrow() domain.Arrow {
	return domain.Arrow{
		Namespace:    "github.com/u/r@nightly",
		ArrowMeta:    domain.ArrowMeta{Name: "Nightly"},
		Variables:    []domain.Variable{{Name: "NEW"}},
		Netbridge:    []netbridge.PortDef{{Name: "new"}},
		Targets:      map[domain.OS]domain.Target{domain.OSDarwinARM64: {}},
		Extends:      &domain.Extends{Arrow: "github.com/u/server", Type: "mod"},
		Extensions:   []domain.ExtensionType{{Key: "new"}},
		Readme:       "the new one",
		SelectorKind: domain.SelectorPointerChannel,
		Resolved:     domain.Resolved{Ref: "nightly", Commit: "c9", Fingerprint: "c9"},
	}
}

func TestRetarget_EmitEvent(
	t *testing.T,
) {
	want := nightlyArrow()
	want.InstalledAt = stableArrow().InstalledAt
	want.UserInstalled, want.Dropped, want.Brought = true, true, true
	want.LastUsedAt = stableArrow().LastUsedAt
	want.Stars = new(120)
	want.StarsCheckedAt = stableArrow().StarsCheckedAt
	want.Usage = stableArrow().Usage
	want.AppPlaced = stableArrow().AppPlaced
	want.SwitchedFrom = "github.com/u/r@stable"
	next := nightlyArrow()
	next.Available = &domain.Available{Ref: "nightly", Commit: "c10"}
	next.Stars = new(3)
	next.Usage = &diskusage.Usage{Bytes: 9, Files: 2}
	command := commands.Retarget{Previous: stableArrow(), Next: next}

	assert.Equal(t, want, command.EmitEvent(nil))
	assert.Equal(t, "github.com/u/r@nightly", command.AggregateID())
	assert.Equal(t, "arrow.retargeted.github.com/u/r@nightly", command.EventName())
	assert.True(t, command.ShouldSnapshot())
}

func TestRetarget_DecidesEveryFieldOfARow(
	t *testing.T,
) {
	decided := map[string]string{
		"Namespace":      "new version",
		"ArrowMeta":      "new version",
		"Variables":      "new version",
		"Netbridge":      "new version",
		"Targets":        "new version",
		"Extends":        "new version",
		"Extensions":     "new version",
		"Readme":         "new version",
		"SelectorKind":   "new version",
		"Resolved":       "new version",
		"InstalledAt":    "carried over",
		"UserInstalled":  "carried over",
		"Dropped":        "carried over",
		"Brought":        "carried over",
		"LastUsedAt":     "carried over",
		"Stars":          "carried over",
		"StarsCheckedAt": "carried over",
		"Available":      "none",
		"Usage":          "carried over",
		"AppPlaced":      "carried over",
		"SwitchedFrom":   "the old row",
	}
	row := reflect.TypeFor[domain.Arrow]()
	fields := make([]string, 0, row.NumField())
	for i := range row.NumField() {
		fields = append(fields, row.Field(i).Name)
	}

	for _, field := range fields {
		assert.Contains(t, decided, field, "say what a switch does with it, here and in Retarget")
	}
	assert.Len(t, decided, len(fields))
}

func TestRetarget_Validate(
	t *testing.T,
) {
	existing := nightlyArrow()
	tests := []struct {
		name    string
		current *domain.Arrow
		want    error
	}{
		{name: "no row yet", current: nil},
		{name: "a row of that version", current: &existing, want: asynxModels.ErrValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorIs(t, commands.Retarget{}.Validate(tt.current), tt.want)
		})
	}
}
