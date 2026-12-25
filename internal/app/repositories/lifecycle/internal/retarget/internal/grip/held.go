package grip

type held struct {
	letGo  func()
	isLent bool
}
