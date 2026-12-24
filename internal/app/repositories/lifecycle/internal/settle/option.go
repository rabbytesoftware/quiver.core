package settle

import "time"

type Option func(*settler)

func WithDetach(
	detach func(fn func()),
) Option {
	return func(s *settler) { s.detach = detach }
}

func WithCommitTimeout(
	timeout time.Duration,
) Option {
	return func(s *settler) { s.commitTimeout = timeout }
}
