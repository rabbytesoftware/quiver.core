package turn

func Keys[K comparable](
	t Turn[K],
) int {
	return len(t.(*turn[K]).lines)
}
