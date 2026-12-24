package steering

type Steering interface {
	GoOn()
	Cancel(
		jobID string,
	) (isCancelled bool)
}
