package assembler

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestPreview_AValueOfALibraryThatIsNotThereYet_IsJudgedWhenTheRunBegins(
	t *testing.T,
) {
	missing := refusedAt("${"+libraryTool+"}", "install", 0)
	tests := map[string]struct {
		change      func(h *household)
		wantPreview error
		wantRun     error
	}{
		"the library isn't catalogued":     {func(h *household) { delete(h.rows, libraryRow) }, nil, missing},
		"the library doesn't export it":    {func(*household) {}, missing, missing},
		"the library exports it":           {func(h *household) { h.exports("./tool") }, nil, nil},
		"the library exports a command":    {func(h *household) { h.exports("a;b") }, refusedAt("a;b", "install", 0), refusedAt("a;b", "install", 0)},
		"the version is a command as well": {func(h *household) { delete(h.rows, libraryRow); h.released("a;b") }, nil, missing},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			h := newHousehold()
			h.rows[mapsRow] = mapsWith(addTool)
			tc.change(h)
			order := domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodInstall}

			_, previewErr := h.assembler().Preview(t.Context(), order)
			_, runErr := h.assembler().Assemble(t.Context(), order)

			assert.Equal(t, detailOf(tc.wantPreview), detailOf(previewErr))
			assert.Equal(t, tc.wantPreview == nil, previewErr == nil)
			assert.Equal(t, detailOf(tc.wantRun), detailOf(runErr))
			assert.Equal(t, tc.wantRun == nil, runErr == nil)
		})
	}
}
