//go:build integration

package kit

type servedFile struct {
	content []byte
	mark    string
	open    chan struct{}
}
