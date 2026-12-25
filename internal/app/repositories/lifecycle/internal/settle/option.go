package settle

import "time"

type Option func(
	s *settler,
)

func WithCommitTimeout(
	timeout time.Duration,
) Option {
	return func(s *settler) { s.commitTimeout = timeout }
}
