package grip

type held struct {
	from func()
	to   func()
}

func (h held) release() {
	if h.from != nil {
		h.from()
	}
	if h.to != nil {
		h.to()
	}
}
