package models

func FoundStars(
	count int,
) *int {
	if count <= 0 {
		return nil
	}
	return &count
}
