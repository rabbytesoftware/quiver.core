package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

// SetVersionOutdatedFn reconciles ns's runtime state with what a version check
// just found. See runtime.SetVersionOutdated for the implementation the
// container wires in, and why the answer is passed as a plain bool rather than
// as an instruction: which transitions are legal belongs to the runtime
// aggregate, not here.
type SetVersionOutdatedFn func(
	ctx context.Context,
	ns domain.Namespace,
	outdated bool,
) error

// WithVersionOutdatedSync makes a version check's answer reach the aggregate
// the frontend's outdated badge actually reads. Without it — and every caller
// that builds a catalog without a runtime to talk to is without it — a version
// check records its finding on the Arrow aggregate alone, exactly as it always
// has.
func WithVersionOutdatedSync(
	fn SetVersionOutdatedFn,
) Option {
	return func(o *options) {
		o.versionOutdatedSync = fn
	}
}
