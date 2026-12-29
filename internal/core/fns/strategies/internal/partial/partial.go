package partial

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/internal/line"
)

const markMode = 0o600

func Open(
	ctx context.Context,
	client *http.Client,
	url string,
	path string,
) (file *os.File, resp *http.Response, held int64, err error) {
	held, version := heldAt(url, path)
	resp, err = ask(ctx, client, url, held, version)
	if err == nil && isUnusable(resp, held, version) {
		_ = resp.Body.Close()
		held = 0
		resp, err = ask(ctx, client, url, held, "")
	}
	if err != nil {
		return nil, nil, 0, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, nil, 0, errors.Join(fmt.Errorf("HTTP %d", resp.StatusCode), resp.Body.Close())
	}
	if held > 0 && resp.StatusCode == http.StatusPartialContent {
		file, err = os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_APPEND, 0)
	} else {
		held = 0
		file, err = restart(url, path, resp)
	}
	if err != nil {
		return nil, nil, 0, errors.Join(err, resp.Body.Close())
	}
	return file, resp, held, nil
}

func Settle(
	path string,
	failure error,
) error {
	if failure == nil {
		return forget(path)
	}
	if _, err := os.Stat(path + config.MarkSuffix); err != nil {
		_ = os.Remove(path)
	}
	return failure
}

func Forsake(
	path string,
	failure error,
) error {
	if !errors.Is(failure, line.ErrCancelled) {
		return failure
	}
	if _, err := os.Stat(path + config.MarkSuffix); err == nil {
		_ = os.Remove(path)
	}
	_ = forget(path)
	return failure
}

func heldAt(
	url string,
	path string,
) (held int64, version string) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, ""
	}
	mark, err := os.ReadFile(filepath.Clean(path + config.MarkSuffix))
	if err != nil {
		return 0, ""
	}
	version, isSameAddress := strings.CutPrefix(string(mark), addressOf(url))
	if !isSameAddress || version == "" {
		return 0, ""
	}
	return info.Size(), version
}

func ask(
	ctx context.Context,
	client *http.Client,
	url string,
	held int64,
	version string,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if held > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", held))
		req.Header.Set("If-Range", version)
	}
	return client.Do(req)
}

func isUnusable(
	resp *http.Response,
	held int64,
	version string,
) bool {
	if held == 0 {
		return false
	}
	if resp.StatusCode == http.StatusPartialContent {
		return !isTheRest(resp, held, version)
	}
	isEncoded := resp.StatusCode == http.StatusOK && resp.Header.Get("Content-Encoding") != ""
	return isEncoded || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable
}

func isTheRest(
	resp *http.Response,
	held int64,
	version string,
) bool {
	var start, end, total int64
	_, err := fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total)
	if err != nil || start != held || end+1 != total || resp.Header.Get("Content-Encoding") != "" {
		return false
	}
	now := versionOf(resp)
	return now == "" || now == version
}

func restart(
	url string,
	path string,
	resp *http.Response,
) (*os.File, error) {
	if err := forget(path); err != nil {
		return nil, err
	}
	file, err := os.Create(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	version := versionOf(resp)
	if version == "" {
		return file, nil
	}
	if err := os.WriteFile(path+config.MarkSuffix, []byte(addressOf(url)+version), markMode); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func forget(
	path string,
) error {
	err := os.Remove(path + config.MarkSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func versionOf(
	resp *http.Response,
) string {
	if resp.Uncompressed || resp.Header.Get("Content-Encoding") != "" {
		return ""
	}
	etag := resp.Header.Get("ETag")
	if etag != "" && !strings.HasPrefix(etag, "W/") {
		return etag
	}
	return resp.Header.Get("Last-Modified")
}

func addressOf(
	url string,
) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:]) + "\n"
}
