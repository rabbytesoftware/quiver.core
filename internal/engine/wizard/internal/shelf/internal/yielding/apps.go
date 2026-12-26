package yielding

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func AppsAside(
	workdir string,
) (apps []string, err error) {
	places, err := pathsIn(filepath.Join(workdir, aside))
	if err != nil {
		return nil, fmt.Errorf("which apps are set aside: %w", err)
	}
	for _, place := range places {
		if filepath.Base(place) == notesFile {
			continue
		}
		entries, err := entriesIn(place)
		if err != nil {
			return nil, fmt.Errorf("which apps are set aside: %w", err)
		}
		apps = append(apps, slices.DeleteFunc(entries, isNoApp)...)
	}
	return apps, nil
}

func isNoApp(
	entry string,
) bool {
	return !strings.HasSuffix(entry, models.BundleExt)
}

func (y *Yielding) isAppAside(
	l models.Layout,
	workdir string,
	entry string,
) (bool, error) {
	for i, place := range y.places(l) {
		entries, err := entriesIn(filepath.Join(workdir, aside, strconv.Itoa(i)))
		if err != nil {
			return false, err
		}
		pointsAt := func(other string) bool { return isLinkInto(entry, filepath.Join(place, filepath.Base(other))) }
		if slices.ContainsFunc(entries, pointsAt) {
			return true, nil
		}
	}
	return false, nil
}

func isLinkInto(
	entry string,
	folder string,
) bool {
	target, err := os.Readlink(entry)
	return err == nil && workfs.Inside(folder, target)
}

func (y *Yielding) setLinksAside(
	l models.Layout,
	app string,
	taker string,
	takers map[string]string,
) error {
	for loc, holder := range takers {
		if holder != taker || !isLinkInto(loc, app) {
			continue
		}
		if err := y.setAside(l, taker, loc); err != nil {
			return fmt.Errorf("set %s aside with its app: %w", loc, err)
		}
	}
	return nil
}
