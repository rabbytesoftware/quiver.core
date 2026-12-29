package strategies

import (
	"bytes"
	"cmp"
	"context"
	goerrors "errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/errors"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/internal/line"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/strategies/internal/partial"
)

type Remote struct {
	client        *http.Client
	bufferSize    int
	maxMemorySize int64
	line          line.Line
	owner         string
	turnTimeout   time.Duration
}

func NewRemote(cfg config.Config) *Remote {
	maxMemorySize := cfg.MaxMemorySize
	if maxMemorySize <= 0 {
		maxMemorySize = config.DefaultMaxMemorySize
	}
	waiting := cfg.Line
	if waiting == nil {
		waiting = line.New()
	}
	return &Remote{
		client:        cfg.HTTPClient,
		bufferSize:    cfg.BufferSize,
		maxMemorySize: maxMemorySize,
		line:          waiting,
		owner:         cfg.Owner,
		turnTimeout:   cfg.TurnTimeout,
	}
}

func (r *Remote) doRequest(ctx context.Context, method, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (r *Remote) GetInfo(ctx context.Context, path string) (int64, string, time.Time, error) {
	resp, err := r.doRequest(ctx, "GET", path)
	if err != nil {
		return 0, "", time.Time{}, errors.Op("GetInfo", path, err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, "", time.Time{}, errors.Op("GetInfo", path, fmt.Errorf("HTTP %d", resp.StatusCode))
	}

	size := resp.ContentLength
	if size < 0 { //nolint:nestif
		if cr := resp.Header.Get("Content-Range"); cr != "" {
			var total int64
			req, _ := http.NewRequestWithContext(ctx, "GET", path, nil)
			req.Header.Set("Range", "bytes=0-0")
			conRange := resp.Header.Get("Content-Range")
			_, err := fmt.Sscanf(conRange, "bytes 0-0/%d", &total)
			if err == nil && total > 0 {
				size = total
			}
		} else {
			buf := make([]byte, r.bufferSize)
			var total int64
			for {
				n, err := resp.Body.Read(buf)
				total += int64(n)

				select {
				case <-ctx.Done():
					return 0, "", time.Time{}, ctx.Err()
				default:
				}

				if err == io.EOF {
					break
				}
				if err != nil {
					return 0, "", time.Time{}, errors.Op("GetInfo", path, err)
				}
			}
			size = total
		}
	}

	modTime := time.Time{}
	if tim := resp.Header.Get("Last-Modified"); tim != "" {
		if parsed, err := http.ParseTime(tim); err == nil {
			modTime = parsed
		}
	}

	return size, "file", modTime, nil
}

func (r *Remote) Exists(ctx context.Context, path string) (bool, error) {
	resp, err := r.doRequest(ctx, "HEAD", path)
	if err != nil {
		return false, errors.Op("Exists", path, err)
	}
	defer resp.Body.Close() //nolint:errcheck

	return resp.StatusCode >= 200 && resp.StatusCode < 400, nil
}

func (r *Remote) IsDir(ctx context.Context, path string) (bool, error) {
	return false, errors.Unsupported("IsDir", "remote URLs")
}

func (r *Remote) IsFile(ctx context.Context, path string) (bool, error) {
	return false, errors.Unsupported("IsFile", "remote URLs")
}

func (r *Remote) Read(ctx context.Context, path string) ([]byte, error) {
	return r.Fetch(ctx, path)
}

func (r *Remote) ReadStream(ctx context.Context, path string) (io.ReadCloser, error) {
	resp, err := r.doRequest(ctx, "GET", path)
	if err != nil {
		return nil, errors.Op("ReadStream", path, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, errors.Op("ReadStream", path, fmt.Errorf("HTTP %d", resp.StatusCode))
	}

	return resp.Body, nil
}

func (r *Remote) Write(ctx context.Context, path string, data []byte) error {
	return errors.Unsupported("Write", "remote URLs")
}

func (r *Remote) WriteStream(ctx context.Context, path string, reader io.Reader) error {
	return errors.Unsupported("WriteStream", "remote URLs")
}

func (r *Remote) Append(ctx context.Context, path string, data []byte) error {
	return errors.Unsupported("Append", "remote URLs")
}

func (r *Remote) List(ctx context.Context, path string) ([]string, error) {
	return nil, errors.Unsupported("List", "remote URLs")
}

func (r *Remote) Mkdir(ctx context.Context, path string, perm os.FileMode) error {
	return errors.Unsupported("Mkdir", "remote URLs")
}

func (r *Remote) MkdirAll(ctx context.Context, path string, perm os.FileMode) error {
	return errors.Unsupported("MkdirAll", "remote URLs")
}

func (r *Remote) Remove(ctx context.Context, path string) error {
	return errors.Unsupported("Remove", "remote URLs")
}

func (r *Remote) RemoveAll(ctx context.Context, path string) error {
	return errors.Unsupported("RemoveAll", "remote URLs")
}

func (r *Remote) Copy(ctx context.Context, src, dst string) error {
	resp, err := r.doRequest(ctx, "GET", src)
	if err != nil {
		return errors.Op("Copy", src, err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if dst == "" && strings.HasSuffix(dst, string(os.PathSeparator)) || strings.TrimSpace(dst) == "" || strings.ContainsRune(dst, 0) {
		return errors.Op("Copy", dst, fmt.Errorf("invalid destination"))
	}

	if resp.StatusCode != http.StatusOK {
		return errors.Op("Copy", src, fmt.Errorf("HTTP %d", resp.StatusCode))
	}

	cleanDst := filepath.Clean(dst)
	dstFile, err := os.Create(cleanDst)
	if err != nil {
		return errors.Op("Copy", cleanDst, err)
	}
	defer dstFile.Close() //nolint:errcheck

	if _, err = io.Copy(dstFile, resp.Body); err != nil {
		return errors.Op("Copy", cleanDst, err)
	}

	return nil
}

func (r *Remote) Move(ctx context.Context, src, dst string) error {
	return errors.Unsupported("Move", "remote URLs")
}

func (r *Remote) Rename(ctx context.Context, src, dst string) error {
	return errors.Unsupported("Rename", "remote URLs")
}

func (r *Remote) Chmod(ctx context.Context, path string, mode os.FileMode) error {
	return errors.Unsupported("Chmod", "remote URLs")
}

func (r *Remote) Chown(ctx context.Context, path string, uid, gid int) error {
	return errors.Unsupported("Chown", "remote URLs")
}

func (r *Remote) Download(
	ctx context.Context,
	url string,
	dst string,
	progress func(int),
) error {
	if strings.TrimSpace(dst) == "" || strings.ContainsRune(dst, 0) {
		return errors.Op("Download", dst, fmt.Errorf("invalid destination"))
	}
	if progress == nil {
		progress = func(int) {}
	}
	seat := r.line.Join(r.owner)
	defer seat.Leave()
	arrived := 0
	path, left := filepath.Clean(dst), cmp.Or(r.turnTimeout, time.Duration(math.MaxInt64))
	for {
		turn, err := seat.Wait(ctx, func() { progress(arrived) })
		if err != nil {
			return errors.Op("Download", url, partial.Forsake(path, err))
		}
		start := time.Now()
		err = r.load(turn, url, path, left, func(received int64, total *int64) {
			seat.Report(received, total)
			arrived = int(received)
			progress(arrived)
		})
		left -= time.Since(start)
		if err == nil || !goerrors.Is(context.Cause(turn), line.ErrOvertaken) {
			return errors.Op("Download", url, partial.Forsake(path, err))
		}
	}
}

func (r *Remote) load(
	turn context.Context,
	url string,
	path string,
	left time.Duration,
	report func(received int64, total *int64),
) error {
	ctx, cancel := context.WithTimeout(turn, left)
	defer cancel()
	limit := cmp.Or(r.client.Timeout, time.Duration(math.MaxInt64))
	watched, end := context.WithCancelCause(ctx)
	defer end(nil)
	silence := time.AfterFunc(limit, func() { end(fmt.Errorf("the server was silent for %s", limit)) })
	defer silence.Stop()

	err := r.receive(watched, url, path, silence, limit, report)
	if err != nil && watched.Err() != nil {
		return context.Cause(watched)
	}
	return err
}

func (r *Remote) receive(
	ctx context.Context,
	url string,
	dst string,
	silence *time.Timer,
	limit time.Duration,
	report func(received int64, total *int64),
) error {
	client := *r.client
	client.Timeout = 0
	file, resp, held, err := partial.Open(ctx, &client, url, dst)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	var total *int64
	if resp.ContentLength >= 0 {
		whole := held + resp.ContentLength
		total = &whole
	}
	written := held
	buf := make([]byte, r.bufferSize)
	for err == nil {
		var n int
		silence.Reset(limit)
		n, err = resp.Body.Read(buf)
		silence.Stop()
		if _, wErr := file.Write(buf[:n]); wErr != nil {
			err = wErr
			break
		}
		written += int64(n)
		if n > 0 {
			report(written, total)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
	}
	if err == io.EOF {
		err = nil
	}
	return partial.Settle(dst, goerrors.Join(err, file.Close()))
}

func (r *Remote) DownloadStream(ctx context.Context, url string, progress func(int)) (io.ReadCloser, error) {
	resp, err := r.doRequest(ctx, "GET", url)
	if err != nil {
		return nil, errors.Op("DownloadStream", url, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, errors.Op("DownloadStream", url, fmt.Errorf("HTTP %d", resp.StatusCode))
	}

	return resp.Body, nil
}

// Do issues an HTTP request and returns the full response.
// A non-2xx status is returned in Response, not as an error, so callers
// can distinguish rate limiting from transport failure.
func (r *Remote) Do(
	ctx context.Context,
	req Request,
) (Response, error) {
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}

	var body io.Reader
	if len(req.Body) > 0 {
		body = bytes.NewReader(req.Body)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, req.URL, body)
	if err != nil {
		return Response{}, errors.Op("Do", req.URL, err)
	}
	for key, values := range req.Headers {
		for _, v := range values {
			httpReq.Header.Add(key, v)
		}
	}

	resp, err := r.client.Do(httpReq)
	if err != nil {
		return Response{}, errors.Op("Do", req.URL, err)
	}
	defer resp.Body.Close() //nolint:errcheck

	// Bound the read: this talks to third-party APIs, so an oversized or
	// hostile response must fail rather than exhaust memory.
	data, err := io.ReadAll(io.LimitReader(resp.Body, r.maxMemorySize+1))
	if err != nil {
		return Response{}, errors.Op("Do", req.URL, err)
	}
	if int64(len(data)) > r.maxMemorySize {
		return Response{}, errors.Op("Do", req.URL,
			fmt.Errorf("response body exceeds %d bytes", r.maxMemorySize))
	}

	return Response{
		Status:  resp.StatusCode,
		Headers: resp.Header,
		Body:    data,
	}, nil
}

func (r *Remote) Fetch(
	ctx context.Context,
	url string,
) ([]byte, error) {
	resp, err := r.Do(ctx, Request{URL: url})
	if err != nil {
		return nil, errors.Op("Fetch", url, err)
	}

	if resp.Status < 200 || resp.Status >= 300 {
		return nil, errors.Op("Fetch", url, fmt.Errorf("HTTP %d", resp.Status))
	}

	return resp.Body, nil
}

func (r *Remote) Validate(ctx context.Context, path string) error {
	exists, err := r.Exists(ctx, path)
	if err != nil {
		return errors.Op("Validate", path, err)
	}
	if !exists {
		return errors.NotFound("Validate", path)
	}

	resp, err := r.doRequest(ctx, "HEAD", path)
	if err != nil {
		return errors.Op("Validate", path, err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return errors.Op("Validate", path, fmt.Errorf("HTTP %d", resp.StatusCode))
	}

	return nil
}
