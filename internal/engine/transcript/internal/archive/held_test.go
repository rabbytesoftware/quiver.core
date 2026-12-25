package archive

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReport_TheSameRunAgain_IsSaidOnce(
	t *testing.T,
) {
	var logged bytes.Buffer
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	h := &held{Run: Run{ID: "run-1"}}

	h.report(errors.New("in use"))
	h.report(errors.New("in use"))

	assert.Equal(t, 1, strings.Count(logged.String(), "run-1"))
}

func isFailingAfter(
	before []outcome,
) bool {
	h := &held{}
	for _, last := range before {
		_ = h.unsaid(last)
	}
	return h.isFailing
}

func TestUnsaid_AFailureIsSaidOnceUntilSomethingWorked(
	t *testing.T,
) {
	refused := errors.New("refused")
	tests := map[string]struct {
		before []outcome
		want   error
	}{
		"the first time":              {nil, refused},
		"it failed before":            {[]outcome{{err: refused}}, nil},
		"nothing was to be done":      {[]outcome{{err: refused}, {}}, nil},
		"something worked in between": {[]outcome{{err: refused}, {hasWorked: true}}, refused},
		"it worked, but not all":      {[]outcome{{err: refused}, {hasWorked: true, err: refused}}, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			h := &held{isFailing: isFailingAfter(tc.before)}

			assert.Equal(t, tc.want, h.unsaid(outcome{err: refused}))
		})
	}
}
