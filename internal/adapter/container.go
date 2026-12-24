package adapter

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

type Container struct {
	Arrow       Stores
	Runtime     Stores
	Quiver      Stores
	PairingCode Stores
	Device      Stores
	Download    Stores
	eventsPath  string
	closers     []io.Closer

	downloadClosers []io.Closer
}

func (c *Container) Close() error {
	errs := []error{}
	for _, cl := range slices.Concat(c.closers, c.downloadClosers) {
		errs = append(errs, cl.Close())
	}
	return errors.Join(errs...)
}

func (c *Container) RenewDownload(
	cause error,
) error {
	shutdown.CloseAll(c.downloadClosers...)
	if err := setAside(c.eventsPath, []string{downloadsFile, downloadsSnapshotsFile}, cause); err != nil {
		return err
	}
	stores, closers, err := openStores(c.eventsPath, "download", downloadsFile, downloadsSnapshotsFile)
	if err != nil {
		return err
	}
	c.Download, c.downloadClosers = stores, closers
	return nil
}

type adapterOpts struct{ homeDir string }

// Option configures adapter.New.
type Option func(*adapterOpts)

// WithHomeDir overrides the home directory used for path resolution,
// bypassing the process-level HOME env var.
func WithHomeDir(dir string) Option {
	return func(o *adapterOpts) { o.homeDir = dir }
}

func New(
	opts ...Option,
) (*Container, error) {
	cfg := adapterOpts{}
	for _, o := range opts {
		o(&cfg)
	}

	eventsPath, err := resolveEventsPath(cfg.homeDir)
	if err != nil {
		return nil, fmt.Errorf("adapter: %w", err)
	}

	var closers []io.Closer

	arrow, arrowClosers, err := openStores(eventsPath, "arrow", "arrow.db", "arrow_snapshots.db")
	if err != nil {
		return nil, err
	}
	closers = append(closers, arrowClosers...)

	runtime, runtimeClosers, err := openStores(eventsPath, "runtime", "runtime.db", "runtime_snapshots.db")
	if err != nil {
		shutdown.CloseAll(closers...)
		return nil, err
	}
	closers = append(closers, runtimeClosers...)

	quiver, quiverClosers, err := openStores(eventsPath, "quiver", "collection.db", "collection_snapshots.db")
	if err != nil {
		shutdown.CloseAll(closers...)
		return nil, err
	}
	closers = append(closers, quiverClosers...)

	pairingCode, pairingCodeClosers, err := openStores(eventsPath, "pairingcode", "pairingcode.db", "pairingcode_snapshots.db")
	if err != nil {
		shutdown.CloseAll(closers...)
		return nil, err
	}
	closers = append(closers, pairingCodeClosers...)

	device, deviceClosers, err := openStores(eventsPath, "device", "device.db", "device_snapshots.db")
	if err != nil {
		shutdown.CloseAll(closers...)
		return nil, err
	}
	closers = append(closers, deviceClosers...)

	if err := setDamagedDownloadsAside(eventsPath); err != nil {
		shutdown.CloseAll(closers...)
		return nil, err
	}
	download, downloadClosers, err := openStores(eventsPath, "download", downloadsFile, downloadsSnapshotsFile)
	if err != nil {
		shutdown.CloseAll(closers...)
		return nil, err
	}
	return &Container{
		Arrow:       arrow,
		Runtime:     runtime,
		Quiver:      quiver,
		PairingCode: pairingCode,
		Device:      device,
		Download:    download,
		eventsPath:  eventsPath,
		closers:     closers,

		downloadClosers: downloadClosers,
	}, nil
}

// resolveEventsPath returns the event-store directory, rooted at homeDir when
// set or the process-level HOME otherwise.
func resolveEventsPath(homeDir string) (string, error) {
	if homeDir != "" {
		return paths.EventsAt(homeDir)
	}
	return paths.Events()
}

// openStores opens the paired event and snapshot database files for one
// aggregate. The two files are opened separately by design: the event store
// is single-connection write-pinned, and asynx's reader issues
// SnapshotStore.Get first on every read, so sharing a file would serialize
// that read behind any in-flight Append.
func openStores(
	eventsPath string,
	name string,
	eventFile string,
	snapshotFile string,
) (Stores, []io.Closer, error) {
	es, err := sqlite.NewEventStore(filepath.Join(eventsPath, eventFile))
	if err != nil {
		return Stores{}, nil, fmt.Errorf("adapter: %s event store: %w", name, err)
	}

	ss, err := sqlite.NewSnapshotStore(filepath.Join(eventsPath, snapshotFile))
	if err != nil {
		_ = es.Close()
		return Stores{}, nil, fmt.Errorf("adapter: %s snapshot store: %w", name, err)
	}

	return Stores{Events: es, Snapshots: ss}, []io.Closer{es, ss}, nil
}
