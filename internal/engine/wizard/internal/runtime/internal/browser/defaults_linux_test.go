//go:build linux

package browser

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultFile_TheFirstListThatNamesOneThatIsThere(
	t *testing.T,
) {
	d := newDesktop(t)
	one, two := d.install(t, "one.desktop"), d.install(t, "two.desktop")
	general := filepath.Join(d.home, "mimeapps.list")
	ofTheDesktop := filepath.Join(d.home, "gnome-mimeapps.list")
	system := filepath.Join(filepath.Dir(d.home), "etc", "mimeapps.list")
	steps := []struct {
		name  string
		list  string
		lines []string
		want  string
	}{
		{"the system's", system, []string{"[Default Applications]", pages + "=two.desktop"}, two},
		{"the person's", general, []string{"[Default Applications]", pages + "=gone.desktop;../one.desktop;one.desktop;"}, one},
		{"the desktop's", ofTheDesktop, []string{"[Added Associations]", pages + "=one.desktop", "[Default Applications]", pages + " = two.desktop"}, two},
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	_, isFound := defaultFile()
	assert.False(t, isFound)

	for _, step := range steps {
		write(t, step.list, step.lines...)

		got, _ := defaultFile()

		assert.Equal(t, step.want, got, step.name)
	}
}

func TestDefaultFile_NoChoiceMade_IsTheOnlyOneThereIs(
	t *testing.T,
) {
	d := newDesktop(t)
	one := d.install(t, "one.desktop")
	d.install(t, "two.desktop")
	known := filepath.Join(d.data, "applications", "mimeinfo.cache")

	write(t, known, "[MIME Cache]", pages+"=one.desktop;one.desktop;")
	got, _ := defaultFile()
	assert.Equal(t, one, got)

	write(t, known, "[MIME Cache]", pages+"=one.desktop;two.desktop;")
	_, isFound := defaultFile()
	assert.False(t, isFound, "nobody can tell which of two")
}
