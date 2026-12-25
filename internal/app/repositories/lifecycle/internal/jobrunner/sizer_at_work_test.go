package jobrunner

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestSizer_AnArrowWhoseLastJobIsStillAtWork_IsAskedLater(
	t *testing.T,
) {
	book := newLedger(nil, func() {}, neverAfter)
	carrier := newCarrier(newCrew(), book, nil, nil, nil, nil, nil)
	carrier.carried["install"] = &task{jobID: "install", namespace: "github.com/acme/maps@v1"}
	asking := newSizer(newCrew(), book, nil, nil, nil, nil, carrier)

	asking.start(t.Context(), downloadjob.Queue{Jobs: []downloadjob.Job{
		{ID: "update", Namespace: "github.com/acme/maps@v1", Verb: downloadjob.VerbUpdate, Stage: downloadjob.StageQueued},
	}})

	assert.Empty(t, asking.asking)
}
