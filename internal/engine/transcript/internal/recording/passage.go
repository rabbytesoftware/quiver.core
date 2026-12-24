package recording

func (r *recording) Last(
	part Part,
) (Kept, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, err := r.look()
	if err != nil {
		return Kept{}, err
	}
	end := max(min(v.end, part.To), v.oldest)
	start, err := v.startOf(part, end)
	if err != nil {
		return Kept{}, err
	}
	text, err := v.read(start, end-start)
	if err != nil {
		return Kept{}, err
	}
	isCut := v.older != "" || v.passed > 0 || start > v.oldest
	return Kept{Text: text, Next: start + int64(len(text)), Truncated: isCut}, nil
}

func (r *recording) Read(
	from int64,
	limit int64,
) ([]byte, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, err := r.look()
	if err != nil {
		return nil, 0, err
	}
	from = max(from, v.oldest, v.passed)
	text, err := v.read(from, min(limit, v.end-from))
	return text, from, err
}

func (r *recording) look() (view, error) {
	size, err := r.currentSize()
	if err != nil {
		return view{}, err
	}
	isShorter := size < r.seen
	if isShorter {
		r.oldest, r.base = r.oldest+r.seen, r.base+r.seen
		r.passed = r.base
	}
	r.seen = size
	return view{
		folder: r.folder,
		name:   r.name,
		older:  r.older,
		oldest: r.oldest,
		passed: r.passed,
		base:   r.base,
		end:    r.base + size,
	}, nil
}
