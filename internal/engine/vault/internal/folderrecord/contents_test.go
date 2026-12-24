package folderrecord_test

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func TestIsArrowFolder(
	t *testing.T,
) {
	tests := []struct {
		folder string
		want   bool
	}{
		{folder: "h/u/r", want: true},
		{folder: "h/u/r@stable", want: true},
		{folder: "h/u/r@release/1.0", want: true},
		{folder: "h/u/r/shop@stable", want: true},
		{folder: "h/folders.json/r@stable", want: true},
		{folder: `h/u/r\..\..`, want: runtime.GOOS != "windows"},
		{folder: ""},
		{folder: "h/u"},
		{folder: "h/u/"},
		{folder: "h/u/r/"},
		{folder: "h/u/.."},
		{folder: "h/u/r/.."},
		{folder: "../u/r"},
		{folder: "/h/u/r"},
		{folder: "folders.json/u/r"},
		{folder: "FOLDERS.json.bak/u/r"},
	}
	for _, tt := range tests {
		t.Run(tt.folder, func(t *testing.T) {
			assert.Equal(t, tt.want, folderrecord.IsArrowFolder(tt.folder))
		})
	}
}
