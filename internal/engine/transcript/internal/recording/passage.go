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
	end := min(v.end, v.placeAt(part.To))
	start, err := v.startOf(part, end)
	if err != nil {
		return Kept{}, err
	}
	text, err := v.read(start, end-start)
	if err != nil {
		return Kept{}, err
	}
	isCut := v.older != "" || v.hasGap() || start > 0
	return Kept{Text: text, Next: v.positionOf(start + int64(len(text))), Truncated: isCut}, nil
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
	start, end := v.placeAt(from), v.end
	isBeforeAGap := v.hasGap() && start < v.split()
	if isBeforeAGap {
		end = v.split()
	}
	text, err := v.read(start, min(limit, end-start))
	return text, v.positionOf(start), err
}

func (r *recording) look() (view, error) {
	size, err := r.currentSize()
	if err != nil {
		return view{}, err
	}
	isShorter := size < r.seen
	if isShorter {
		r.base += r.seen
	}
	r.seen = size
	v := view{folder: r.folder, name: r.name, older: r.older, oldest: r.oldest, olderEnd: r.olderEnd, base: r.base}
	v.end = v.split() + size
	return v, nil
}
