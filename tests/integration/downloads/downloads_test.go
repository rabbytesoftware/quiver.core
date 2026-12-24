//go:build integration

package downloads_test

import (
	"bytes"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const fileSize = 512 << 10

type DownloadsSuite struct {
	kit.IntegrationSuite
}

func TestMain(
	m *testing.M,
) {
	kit.Main(m)
}

func TestDaemon(
	t *testing.T,
) {
	kit.RunDaemon(t)
}

func TestDownloadsIntegration(
	t *testing.T,
) {
	suite.Run(t, new(DownloadsSuite))
}

func contentOf(
	name string,
) []byte {
	return bytes.Repeat([]byte(name+"\n"), fileSize/(len(name)+1))
}

func (s *DownloadsSuite) addArrow(
	env *kit.Env,
	name string,
	manifest string,
) (ns string) {
	key := "quiver-test/" + name
	s.Repos.Set(key, kit.BuildTaggedRepo(s.T(), "v1", []byte(manifest)))
	s.T().Cleanup(func() { s.Repos.Delete(key) })
	ns = kit.NSFor(key, "v1")
	s.Require().Equal(http.StatusCreated, env.TypedClient(s.T()).Add(ns))
	return ns
}

func (s *DownloadsSuite) installedFile(
	home string,
	name string,
) (content []byte, found bool) {
	err := filepath.WalkDir(filepath.Join(home, "namespaces"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Name() != name {
			return err
		}
		found = true
		content, err = os.ReadFile(path)
		return err
	})
	s.Require().NoError(err)
	return content, found
}
