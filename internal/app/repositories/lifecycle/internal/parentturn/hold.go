package parentturn

type hold struct {
	by        Holder
	isWaiting bool
	over      chan struct{}
}

func (h *hold) hinders(
	asking Holder,
) bool {
	isBehind := h.isWaiting && asking.isLeaving()
	return !isBehind && asking.isHinderedBy(h.by)
}
