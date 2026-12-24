//go:build integration

package downloads_test

import (
	"strconv"

	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *DownloadsSuite) TestResume_TheFileIsWholeWhateverTheServerDoes() {
	first, second := contentOf("first"), contentOf("second")
	continued := []string{"", "bytes=" + strconv.Itoa(len(first)/2) + "-"}
	testCases := []struct {
		name    string
		arrange func(files *kit.FileServer)
		want    []byte
	}{
		{"it continues a file", func(*kit.FileServer) {}, first},
		{"it has no ranges", (*kit.FileServer).WithoutRanges, first},
		{"the file changed between two parts", func(files *kit.FileServer) { files.Serve("file.bin", second) }, second},
	}
	for _, tc := range testCases {
		s.Run(tc.name, func() {
			files := kit.NewFileServer(s.T())
			url, release := files.ServeHalf("file.bin", first)
			env := s.NewEnv()
			quiver := env.CLIClient(s.T())
			ns := s.addArrow(env, "resumed", installing(fetchStep(url, "file.bin")))
			jobID := kit.Begin(s.T(), quiver, ns, "install")
			kit.WaitReceived(s.T(), quiver, jobID, int64(len(first)/2))

			s.Require().NoError(quiver.PauseDownload(s.T().Context(), jobID))
			files.WaitDropped()
			tc.arrange(files)
			release()
			s.Require().NoError(quiver.ResumeDownload(s.T().Context(), jobID))

			job := kit.WaitForJob(s.T(), quiver, jobID, kit.Finished)
			s.Equal("done", job.Stage, "%+v", job.Failure)
			s.Equal(continued, files.RangesAsked("file.bin"))
			installed, _ := s.installedFile(env.Home, "file.bin")
			s.Equal(kit.DigestOf(tc.want), kit.DigestOf(installed))
		})
	}
}
