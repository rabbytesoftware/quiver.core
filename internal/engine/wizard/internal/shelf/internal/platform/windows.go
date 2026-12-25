package platform

import (
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/cli"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/desktop/lnk"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/discover"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/fsguard"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/host"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/pathenv"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/userpath"
)

func windows(
	h host.Host,
	seams Seams,
) Platform {
	scan := discover.Scan{Rule: discover.ExeSuffix()}
	editor := userpath.NewEditor(seams.UserPath)
	commands, apps := cli.NewPathDir(scan, editor, editor), lnk.New(scan)
	return Platform{
		CLI:      commands,
		Desktop:  apps,
		Path:     pathenv.NewWindows(h, editor),
		SafeName: windowsSafeName,

		Claimants: []models.Claimant{apps},
		Folders:   commands,
	}
}

func windowsSafeName(
	name string,
) bool {
	if !fsguard.SafeName(name) || domain.IsWindowsReservedName(name) {
		return false
	}
	return !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ")
}
