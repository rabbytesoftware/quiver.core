package recording

func (r *recording) Last(
	part Part,
) (Kept, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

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
	r.mu.RLock()
	defer r.mu.RUnlock()

	v, err := r.look()
	if err != nil {
		return nil, 0, err
	}
	from = max(from, v.oldest, v.passed)
	text, err := v.read(from, limit)
	r.seen.note(from + int64(len(text)) - v.base)
	return text, from, err
}

func (r *recording) look() (view, error) {
	before := r.seen.size()
	size, err := r.currentSize()
	return r.viewOf(size, before), err
}

func (r *recording) viewOf(
	size int64,
	before int64,
) view {
	v := view{folder: r.folder, name: r.name, older: r.older, oldest: r.oldest, passed: r.passed, base: r.base}
	isShorter := size < before
	if isShorter {
		v.oldest, v.base = v.oldest+before, v.base+before
		v.passed = v.base
	}
	v.end = v.base + size
	return v
}
