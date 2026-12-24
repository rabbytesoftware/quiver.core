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
