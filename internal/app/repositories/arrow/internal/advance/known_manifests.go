package advance

import (
	"slices"
	"strings"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const knownReleases = 2

type knownManifests struct {
	mu    sync.Mutex
	byRow map[domain.Namespace][]manifest.Fetched
}

func (k *knownManifests) keep(
	ns domain.Namespace,
	fetched manifest.Fetched,
) {
	k.mu.Lock()
	defer k.mu.Unlock()
	others := slices.DeleteFunc(slices.Clone(k.byRow[ns]), isOf(fetched.Release))
	kept := append(others, fetched)
	k.byRow[ns] = kept[max(0, len(kept)-knownReleases):]
}

func (k *knownManifests) at(
	ns domain.Namespace,
	release domain.Available,
) (manifest.Fetched, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	index := slices.IndexFunc(k.byRow[ns], isOf(release))
	if index < 0 {
		return manifest.Fetched{}, false
	}
	return k.byRow[ns][index], true
}

func (k *knownManifests) forget(
	ns domain.Namespace,
) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.byRow, ns)
}

func isOf(
	release domain.Available,
) func(manifest.Fetched) bool {
	return func(fetched manifest.Fetched) bool {
		return fetched.Release.Ref == release.Ref && strings.EqualFold(fetched.Release.Commit, release.Commit)
	}
}
