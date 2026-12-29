//go:build integration

package concurrency_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func fetching(
	url string,
) []byte {
	return fmt.Appendf(nil, `schema: "arrow@v0"
metadata:
  name: fetching
  description: an arrow that fetches one file
targets:
  "*":
    lifecycle:
      install:
        - type: fetch
          title: Fetch
          url: %q
          to: ./file
          timeout: 1m
          exit_on_failure: true
      uninstall:
        - type: run
          title: Uninstall
          command: echo gone
          timeout: 10s
          exit_on_failure: false
`, url)
}

func (s *ConcurrencySuite) nextDownload(
	conn *websocket.Conn,
) download.DTO {
	s.Require().NoError(conn.SetReadDeadline(time.Now().Add(60 * time.Second)))
	for {
		var frame dto.ArrowRuntimeDTO
		s.Require().NoError(conn.ReadJSON(&frame))
		if shown := downloadIn(frame); shown != nil {
			return *shown
		}
	}
}

func downloadIn(
	frame dto.ArrowRuntimeDTO,
) *download.DTO {
	if frame.ActiveRun == nil {
		return nil
	}
	for _, step := range frame.ActiveRun.Steps {
		if step.Download != nil {
			return step.Download
		}
	}
	return nil
}

func (s *ConcurrencySuite) TestConcurrency_TwoInstalls_DownloadOneAfterTheOther() {
	asked, letGo := make(chan string, 2), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		asked <- r.URL.Path
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write([]byte("01234"))
		_ = http.NewResponseController(w).Flush()
		<-letGo
		_, _ = w.Write([]byte("56789"))
	}))
	s.T().Cleanup(server.Close)
	release := sync.OnceFunc(func() { close(letGo) })
	s.T().Cleanup(release)
	env := s.NewEnv()
	tc, client := env.TypedClient(s.T()), env.Client(s.T())
	arrows := []string{kit.NSFor("quiver-test/first", "v1"), kit.NSFor("quiver-test/second", "v1")}
	watched := make([]*websocket.Conn, len(arrows))
	for i, name := range []string{"first", "second"} {
		s.Repos.Set("quiver-test/"+name, kit.BuildTaggedRepo(s.T(), "v1", fetching(server.URL+"/"+name)))
		s.Require().Equal(http.StatusCreated, tc.Add(arrows[i]))
		conn, err := client.DialRuntime(arrows[i])
		s.Require().NoError(err)
		s.T().Cleanup(func() { _ = conn.Close() })
		watched[i] = conn
	}

	s.Require().Equal(http.StatusAccepted, tc.Install(arrows[0], nil))
	loading := s.nextDownload(watched[0])
	s.Require().Equal(http.StatusAccepted, tc.Install(arrows[1], nil))
	waiting := s.nextDownload(watched[1])

	total := int64(10)
	s.Equal(download.DTO{State: "loading", Received: 5, Total: &total}, loading)
	s.Equal(download.DTO{State: "waiting", Place: 1}, waiting)
	s.Equal("/first", <-asked)
	s.Empty(asked, "the second asks for nothing while it waits")
	release()
	for _, ns := range arrows {
		env.WaitForState(s.T(), ns, domain.ArrowStateReady, 60*time.Second)
	}
	s.Equal("/second", <-asked)
}

func (s *ConcurrencySuite) TestConcurrency_ADownload_IsPausedAndThenCancelled() {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write([]byte("01234"))
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	s.T().Cleanup(server.Close)
	env := s.NewEnv()
	tc, client, ns := env.TypedClient(s.T()), env.Client(s.T()), kit.NSFor("quiver-test/held", "v1")
	s.Repos.Set("quiver-test/held", kit.BuildTaggedRepo(s.T(), "v1", fetching(server.URL)))
	s.Require().Equal(http.StatusCreated, tc.Add(ns))
	conn, err := client.DialRuntime(ns)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _ = conn.Close() })
	s.Require().Equal(http.StatusAccepted, tc.Install(ns, nil))
	s.Equal("loading", s.nextDownload(conn).State)

	s.Equal(http.StatusNoContent, client.ChangeDownload(ns, `{"paused":true}`))
	for s.nextDownload(conn).State != "paused" {
		continue
	}
	s.Equal(http.StatusNoContent, client.CancelDownload(ns))

	returned := kit.WaitForLastReturn(s.T(), tc, ns, 0, 60*time.Second).LastReturn
	s.Equal([]string{"_install", "cancelled"}, []string{returned.Method, returned.Outcome})
	s.Equal(http.StatusNotFound, client.CancelDownload(ns))
}
