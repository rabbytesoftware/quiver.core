package discovery

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStream_Send(
	t *testing.T,
) {
	result := Result{Namespace: "github.com/acme/jira"}
	var sent []Result

	newStream(func(r Result) { sent = append(sent, r) }, everyArrow).send(result)
	newStream(nil, everyArrow).send(result)

	assert.Equal(t, []Result{result}, sent)
}
