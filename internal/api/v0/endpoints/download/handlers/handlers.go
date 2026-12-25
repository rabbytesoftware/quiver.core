package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

type Handlers struct {
	svc usecases.DownloadUsecase
}

func New(
	svc usecases.DownloadUsecase,
) *Handlers {
	return &Handlers{svc: svc}
}

// @Summary      Read the download queue
// @Description  Returns the jobs of the queue: the ones installing first, then the ones waiting in the order they will download, then the last finished ones. Use the WebSocket upgrade on the same route to follow the queue instead.
// @Tags         downloads
// @Produce      json
// @Success      200  {object}  libs.QueryResponse{data=download.QueueDTO}
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /download [get]
func (h *Handlers) Queue(
	c *gin.Context,
) {
	queue, err := h.svc.Queue(c.Request.Context())
	if err != nil {
		libs.WriteFailure(c, err, "")
		return
	}
	libs.WriteQueryOK(c, download.QueueDTOFrom(queue))
}

// @Summary      Clear the finished downloads
// @Description  Forgets the jobs that are done, failed or cancelled, and deletes the files a failed one kept.
// @Tags         downloads
// @Success      200  {object}  libs.MutationResponse
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /download [delete]
func (h *Handlers) ClearFinished(
	c *gin.Context,
) {
	if err := h.svc.ClearFinished(c.Request.Context()); err != nil {
		libs.WriteFailure(c, err, "")
		return
	}
	libs.WriteMutationOK(c, http.StatusOK, "")
}

// @Summary      Pause the download queue
// @Description  Stops the current download and keeps what it had. Only the job at the front of the queue can be paused.
// @Tags         downloads
// @Param        job  path  string  true  "Job id"
// @Success      200  {object}  libs.MutationResponse
// @Failure      404  {object}  libs.ErrResponse  "No such job"
// @Failure      422  {object}  libs.ErrResponse  "The job is not at the front, is installing already, or is finished"
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /download/{job}/pause [post]
func (h *Handlers) Pause(
	c *gin.Context,
) {
	control(c, h.svc.Pause)
}

// @Summary      Resume the download queue
// @Description  Lets a paused queue go on from where it was. Only the job at the front of the queue can be resumed.
// @Tags         downloads
// @Param        job  path  string  true  "Job id"
// @Success      200  {object}  libs.MutationResponse
// @Failure      404  {object}  libs.ErrResponse  "No such job"
// @Failure      422  {object}  libs.ErrResponse  "The job is not at the front, is installing already, or is finished"
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /download/{job}/resume [post]
func (h *Handlers) Resume(
	c *gin.Context,
) {
	control(c, h.svc.Resume)
}

// @Summary      Cancel a download
// @Description  Takes a waiting job out of the queue and deletes its files. A job whose steps have started can no longer be cancelled, except a switch: its steps are ended and the arrow stays the version it was. Once those steps have run a switch can't be cancelled any more. If the app is open then, the switch waits and goes on when it is closed.
// @Tags         downloads
// @Param        job  path  string  true  "Job id"
// @Success      200  {object}  libs.MutationResponse
// @Failure      404  {object}  libs.ErrResponse  "No such job"
// @Failure      422  {object}  libs.ErrResponse  "The job is installing already, or is finished"
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /download/{job} [delete]
func (h *Handlers) Cancel(
	c *gin.Context,
) {
	control(c, h.svc.Cancel)
}

// @Summary      Move a download
// @Description  Puts a waiting job at another place of the queue. Position 0 downloads it now, and also ends a pause. One that has to wait for another arrow goes behind the job that downloads or is paused instead, and ends no pause. A position past the end means last.
// @Tags         downloads
// @Accept       json
// @Param        job   path  string                   true  "Job id"
// @Param        body  body  download.MoveRequestDTO  true  "The new place"
// @Success      200  {object}  libs.MutationResponse
// @Failure      400  {object}  libs.ErrResponse  "No position, or a negative one"
// @Failure      404  {object}  libs.ErrResponse  "No such job"
// @Failure      422  {object}  libs.ErrResponse  "The job is installing already, or is finished"
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /download/{job}/move [post]
func (h *Handlers) Move(
	c *gin.Context,
) {
	position, ok := positionOf(c)
	if !ok {
		libs.WriteErr(c, http.StatusBadRequest, "position is required and starts at 0", "")
		return
	}
	control(c, func(ctx context.Context, id string) error { return h.svc.Move(ctx, id, position) })
}

func positionOf(
	c *gin.Context,
) (position int, ok bool) {
	req := download.MoveRequestDTO{}
	if err := c.ShouldBindJSON(&req); err != nil || req.Position == nil {
		return 0, false
	}
	return *req.Position, *req.Position >= 0
}

func control(
	c *gin.Context,
	act func(ctx context.Context, id string) error,
) {
	if err := act(c.Request.Context(), c.Param("job")); err != nil {
		libs.WriteFailure(c, err, "")
		return
	}
	libs.WriteMutationOK(c, http.StatusOK, "")
}
