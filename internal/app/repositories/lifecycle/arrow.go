package lifecycle

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/rowremoval"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
)

type Arrow interface {
	bracket.Arrow
	settle.Arrow
	deps.Arrow
	retarget.Arrow
	admission.Rows
	keeping.Marker
	keeping.Rows
	rowremoval.Arrow
}
