package jobrunner

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestSizes_AddUpEveryArrowOfTheJob(
	t *testing.T,
) {
	known := sizes{
		"app":  {Files: 2, Held: 3, Total: new(int64(10))},
		"dep":  {Files: 1, Total: new(int64(5))},
		"gone": {Files: 9, Total: new(int64(90))},
	}
	asked := known.of([]domainRuntime.RunOrder{{Namespace: "dep"}, {Namespace: "app"}})
	fetching := asked.with("dep", downloadjob.Progress{Files: 1, Received: 4})

	testCases := []struct {
		name string
		got  sizes
		want downloadjob.Progress
	}{
		{"before the first file", asked, downloadjob.Progress{Files: 3, Received: 3, Total: new(int64(15))}},
		{"while one is fetched", fetching, downloadjob.Progress{Files: 3, Received: 7, Total: new(int64(15))}},
		{
			"when the server says another size",
			fetching.with("dep", downloadjob.Progress{Files: 1, Received: 4, Total: new(int64(6))}),
			downloadjob.Progress{Files: 3, Received: 7, Total: new(int64(16))},
		},
		{
			"when one is not known",
			known.of([]domainRuntime.RunOrder{{Namespace: "app"}, {Namespace: "new"}}),
			downloadjob.Progress{Files: 2, Received: 3},
		},
		{"when there is nothing", sizes{}, downloadjob.Progress{Total: new(int64)}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.got.progress())
		})
	}
}
