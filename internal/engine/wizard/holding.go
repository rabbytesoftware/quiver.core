package wizard

import stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"

func ClaimHolding(
	folder string,
	owner string,
) error {
	return stepdownload.ClaimHolding(folder, owner)
}

func ClearHolding(
	folder string,
) error {
	return stepdownload.ClearHolding(folder)
}
