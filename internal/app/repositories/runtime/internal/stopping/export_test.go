package stopping

func Waiting(
	s Stopping,
) int {
	return len(s.(*stopping).waiting)
}
