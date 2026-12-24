package proclist_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func entry(
	pid int,
	parent int,
	name string,
) proclist.Entry {
	return proclist.Entry{ProcessID: domainRuntime.ProcessID{PID: pid, Birth: "1"}, Parent: parent, Name: name}
}

func TestWithBelow_TakesTheRootsAndAllTheyStarted(
	t *testing.T,
) {
	entries := []proclist.Entry{
		entry(5, 4, "grandchild"), entry(1, 0, "app"), entry(4, 3, "child"), entry(3, 1, "root"), entry(2, 1, "sibling"),
	}
	isRoot := func(entry proclist.Entry) bool { return entry.Name == "root" }

	assert.Equal(t, []proclist.Entry{entries[0], entries[2], entries[3]}, proclist.WithBelow(entries, isRoot))
	assert.Empty(t, proclist.WithBelow(entries[:3], isRoot))
	assert.Empty(t, proclist.WithBelow(nil, isRoot))
}

func TestWithBelow_OlderThanTheOneWithItsParentsNumber_IsNotItsChild(
	t *testing.T,
) {
	root, older := entry(3, 1, "root"), entry(4, 3, "older")
	root.StartedAt, older.StartedAt = time.Unix(20, 0), time.Unix(10, 0)
	isRoot := func(entry proclist.Entry) bool { return entry.Name == "root" }

	assert.Equal(t, []proclist.Entry{root}, proclist.WithBelow([]proclist.Entry{root, older}, isRoot))
}
