//go:build integration

package kit

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type servedFile struct {
	content []byte
	mark    string
	open    chan struct{}
}

type FileServer struct {
	mu      sync.Mutex
	url     string
	ranges  bool
	files   map[string]servedFile
	asked   map[string][]string
	held    chan struct{}
	dropped chan struct{}
	stopped chan struct{}
}

func NewFileServer(
	t *testing.T,
) *FileServer {
	t.Helper()
	server := &FileServer{
		ranges: true, files: map[string]servedFile{}, asked: map[string][]string{},
		held: make(chan struct{}, 1), dropped: make(chan struct{}, 1), stopped: make(chan struct{}),
	}
	listening := httptest.NewServer(server)
	server.url = listening.URL
	t.Cleanup(listening.Close)
	t.Cleanup(func() { close(server.stopped) })
	return server
}

func (f *FileServer) WithoutRanges() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ranges = false
}

func (f *FileServer) Serve(
	name string,
	content []byte,
) string {
	open := make(chan struct{})
	close(open)
	return f.put(name, servedFile{content: content, open: open})
}

func (f *FileServer) ServeHalf(
	name string,
	content []byte,
) (url string, release func()) {
	open := make(chan struct{})
	return f.put(name, servedFile{content: content, open: open}), sync.OnceFunc(func() { close(open) })
}

func (f *FileServer) put(
	name string,
	file servedFile,
) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	file.mark = `"` + strconv.Itoa(len(f.files)) + "-" + DigestOf(file.content) + `"`
	f.files["/"+name] = file
	return f.url + "/" + name
}

func signal(
	told chan<- struct{},
) {
	select {
	case told <- struct{}{}:
	default:
	}
}

func (f *FileServer) WaitHeld() {
	<-f.held
}

func (f *FileServer) WaitDropped() {
	<-f.dropped
}

func (f *FileServer) RangesAsked(
	name string,
) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.asked["/"+name]...)
}

func (f *FileServer) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	file, ranges, found := f.ask(r)
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("ETag", file.mark)
	from := 0
	if ranges && r.Header.Get("If-Range") == file.mark {
		from = firstByte(r.Header.Get("Range"))
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(file.content)-from))
	if from > 0 {
		last := strconv.Itoa(len(file.content) - 1)
		w.Header().Set("Content-Range", "bytes "+strconv.Itoa(from)+"-"+last+"/"+strconv.Itoa(len(file.content)))
		w.WriteHeader(http.StatusPartialContent)
	}
	if r.Method == http.MethodHead {
		return
	}
	f.send(w, r, file, from)
}

func (f *FileServer) ask(
	r *http.Request,
) (file servedFile, ranges, found bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	file, found = f.files[r.URL.Path]
	if r.Method == http.MethodGet {
		f.asked[r.URL.Path] = append(f.asked[r.URL.Path], r.Header.Get("Range"))
	}
	return file, f.ranges, found
}

func (f *FileServer) send(
	w http.ResponseWriter,
	r *http.Request,
	file servedFile,
	from int,
) {
	half := max(from, len(file.content)/2)
	_, _ = w.Write(file.content[from:half])
	_ = http.NewResponseController(w).Flush()
	signal(f.held)
	select {
	case <-file.open:
		_, _ = w.Write(file.content[half:])
	case <-r.Context().Done():
		signal(f.dropped)
	case <-f.stopped:
	}
}

func firstByte(
	header string,
) int {
	first, _ := strings.CutSuffix(strings.TrimPrefix(header, "bytes="), "-")
	from, err := strconv.Atoi(first)
	if err != nil {
		return 0
	}
	return from
}
