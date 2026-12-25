//go:build integration

package selfupdate_test

type state struct {
	Job        string
	Commit     string
	Name       string
	File       string
	IsOutdated bool
}
