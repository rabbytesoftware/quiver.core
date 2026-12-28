package usecases

import (
	"context"
	"fmt"
	"os"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

type SystemUsecase interface {
	Shutdown(
		ctx context.Context,
	) (models.ShutdownInfo, error)
}

type systemUsecase struct {
	stop      func()
	startedBy string
}

func NewSystemUsecase(
	stop func(),
	startedBy string,
) SystemUsecase {
	return &systemUsecase{stop: stop, startedBy: startedBy}
}

func (u *systemUsecase) Shutdown(
	_ context.Context,
) (models.ShutdownInfo, error) {
	if u.stop == nil {
		return models.ShutdownInfo{}, fmt.Errorf("shutdown: no stop function wired: %w", apperrors.ErrStateViolation)
	}

	exe, err := os.Executable()
	if err != nil {
		return models.ShutdownInfo{}, fmt.Errorf("shutdown: resolve executable: %w", err)
	}

	info := models.ShutdownInfo{PID: os.Getpid(), Exe: exe, Args: os.Args[1:], StartedBy: u.startedBy}
	u.stop()

	return info, nil
}
