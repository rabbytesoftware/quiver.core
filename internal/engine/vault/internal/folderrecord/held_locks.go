package folderrecord

type heldLocks []func()

func (h heldLocks) release() {
	for _, unlock := range h {
		unlock()
	}
}
