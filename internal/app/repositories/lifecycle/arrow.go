package lifecycle

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
<<<<<<< HEAD
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
=======
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
)

type Arrow interface {
	bracket.Arrow
	settle.Arrow
	deps.Arrow
<<<<<<< HEAD
	retarget.Arrow
=======
	admission.Rows
	keeping.Marker
>>>>>>> 0bde1c23
}
