package browser

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestChosen_IsAskedAtTheStartOfARunAndThenOnceAMinute(
	t *testing.T,
) {
	asked, now := 0, time.Now()
	theirs := &chosen{
		find: func() (person, bool) {
			asked++
			return byPath{program: theBrowser}, true
		},
		now: func() time.Time { return now },
	}

	assert.Equal(t, byPath{program: theBrowser}, theirs.recent())
	now = now.Add(askedEvery - 1)
	_ = theirs.recent()
	assert.Equal(t, 1, asked)

	_ = theirs.ask()
	now = now.Add(askedEvery - 1)
	_ = theirs.recent()
	assert.Equal(t, 2, asked, "a run that starts asks for all of them")

	now = now.Add(1)
	_ = theirs.recent()
	assert.Equal(t, 3, asked)
}

func TestChosen_NobodyKnows_IsNobody(
	t *testing.T,
) {
	theirs := &chosen{find: func() (person, bool) { return nil, false }, now: time.Now}

	for _, answer := range []person{theirs.ask(), theirs.recent()} {
		assert.False(t, answer.isNamed("browser"))
		assert.False(t, answer.isIt(running(1, 0, theBrowser)))
		assert.False(t, answer.isCalledLike(running(1, 0, theBrowser)))
	}
}
