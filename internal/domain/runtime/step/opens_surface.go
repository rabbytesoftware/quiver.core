package step

func OpensSurface(
	s Step,
) bool {
	run, ok := s.(RunStep)
	return ok && run.UI != nil
}
