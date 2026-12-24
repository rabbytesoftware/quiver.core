package archive

import "errors"

type outcome struct {
	hasWorked bool
	err       error
}

func (o outcome) and(
	next outcome,
) outcome {
	return outcome{hasWorked: o.hasWorked || next.hasWorked, err: errors.Join(o.err, next.err)}
}
