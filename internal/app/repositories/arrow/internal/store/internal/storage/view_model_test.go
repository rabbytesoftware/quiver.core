package storage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestViewModel_Version(
	t *testing.T,
) {
	bare := domain.Namespace("github.com/user/pkg")
	pin := storage.VersionRef{Namespace: bare.WithRef("fedcba9"), Metadata: domain.Arrow{SelectorKind: domain.SelectorPin}}
	commit := storage.VersionRef{Namespace: bare.WithRef("abcdef1"), Metadata: domain.Arrow{SelectorKind: domain.SelectorCommit}}
	vm := &storage.ViewModel{Namespace: bare, Versions: []storage.VersionRef{pin, commit}}

	testCases := []struct {
		name string
		ref  string
		want storage.VersionRef
		ok   bool
	}{
		{name: "its ref", ref: "fedcba9", want: pin, ok: true},
		{name: "a commit in another case", ref: "ABCDEF1", want: commit, ok: true},
		{name: "a pin in another case", ref: "FEDCBA9"},
		{name: "a ref it does not hold", ref: "v1.0.0"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := vm.Version(bare.WithRef(tc.ref))

			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}
