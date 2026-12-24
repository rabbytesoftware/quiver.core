package download_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const queue = `{"paused":true,"jobs":[` +
	`{"id":"a","namespace":"github.com/user/app@v1","verb":"install","stage":"queued","position":0,"received":25,"total":100},` +
	`{"id":"b","namespace":"github.com/user/db@v2","verb":"update","stage":"queued","position":1,"total":null},` +
	`{"id":"c","namespace":"github.com/user/old@v1","verb":"install","stage":"done","position":null,"received":7,"total":7}]}`

func TestList_ATableOfTheQueue(
	t *testing.T,
) {
	d := &daemon{status: http.StatusOK, answer: `{"success":true,"data":` + queue + `}`}

	out, err := run(t, d, "table", "list")

	require.NoError(t, err)
	rows := [][]string{}
	for line := range strings.Lines(out) {
		rows = append(rows, strings.Fields(line))
	}
	assert.Equal(t, [][]string{
		{"JOB", "ARROW", "VERB", "STAGE", "DOWNLOADED"},
		{"a", "github.com/user/app@v1", "install", "paused", "25%"},
		{"b", "github.com/user/db@v2", "update", "queued"},
		{"c", "github.com/user/old@v1", "install", "done", "100%"},
	}, rows)
}

func TestList_AnEmptyQueue(
	t *testing.T,
) {
	d := &daemon{status: http.StatusOK, answer: `{"success":true,"data":{"paused":false,"jobs":[]}}`}

	out, err := run(t, d, "table", "list")

	require.NoError(t, err)
	assert.Contains(t, out, "no downloads")
}

func TestList_JSONIsTheAnswerOfTheAPI(
	t *testing.T,
) {
	d := &daemon{status: http.StatusOK, answer: `{"success":true,"data":` + queue + `}`}

	out, err := run(t, d, "json", "list")

	require.NoError(t, err)
	answer := decoded(t, out)
	assert.Equal(t, true, answer["paused"])
	assert.Len(t, answer["jobs"], 3)
	assert.Equal(t, []string{"GET /v0/download"}, d.asked)
}
