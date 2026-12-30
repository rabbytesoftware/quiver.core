package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	"github.com/rabbytesoftware/quiver.core/internal/api/middleware"
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	followWriteTimeout = 10 * time.Second
	followReadLimit    = 1024
	followPingEvery    = 30 * time.Second
	newestOutput       = -1
)

type Handlers struct {
	svc usecases.RuntimeUsecase
}

func New(svc usecases.RuntimeUsecase) *Handlers {
	return &Handlers{svc: svc}
}

// @Summary      Execute method
// @Description  Triggers a lifecycle method on an arrow (install, uninstall, execute, stop, update, or any custom method defined in the manifest). Returns 202 Accepted immediately when work started; progress is streamed via WebSocket. Returns 200 when there was nothing to do (install of an installed arrow, update of an arrow with nothing newer): no runtime event follows.
// @Tags         runtime
// @Accept       json
// @Param        ns      path  string                          true   "Arrow namespace"
// @Param        method  path  string                          true   "Method name (install | uninstall | execute | stop | update | <custom>)"
// @Param        body    body  apidto.ExecuteMethodRequestDTO  false  "Optional variables"
// @Success      200     {object}  libs.MutationResponse             "No-op: already installed, or nothing newer to update to"
// @Success      202     {object}  libs.MutationResponse             "Method accepted"
// @Failure      400     {object}  libs.ErrResponse                  "Invalid request, or a reserved variable was set"
// @Failure      404     {object}  libs.ErrResponse                  "Arrow not found"
// @Failure      409     {object}  libs.ErrResponse                  "Arrow already running, a cyclic dependency, or another identity's workdir occupies this identity's path (no step runs)"
// @Failure      422     {object}  libs.ErrResponse                  "State violation, e.g. an update while the previous one is still settling"
// @Failure      500     {object}  libs.ErrResponse                  "Internal error"
// @Router       /runtime/{ns}/{method} [post]
func (h *Handlers) Execute(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	method := c.Param("method")

	var req apidto.ExecuteMethodRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		req = apidto.ExecuteMethodRequestDTO{}
	}

	var (
		err     error
		started = true
	)
	switch method {
	case "install":
		started, err = h.svc.Install(c.Request.Context(), ns, req.Variables)
	case "uninstall":
		err = h.svc.Uninstall(c.Request.Context(), ns, req.Variables)
	case "execute":
		err = h.svc.Execute(c.Request.Context(), ns, domain.MethodExecute, req.Variables)
	case "stop":
		err = h.svc.Stop(c.Request.Context(), ns)
	case "_update", "update":
		started, err = h.svc.Update(c.Request.Context(), ns, req.Variables)
	default:
		err = h.svc.Execute(c.Request.Context(), ns, method, req.Variables)
	}

	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}

	status := http.StatusAccepted
	if !started {
		status = http.StatusOK
	}
	libs.WriteMutationOK(c, status, string(ns))
}

// @Summary      Pause, resume or move a download
// @Tags         runtime
// @Accept       json
// @Param        ns    path  string              true  "Arrow namespace"
// @Param        body  body  download.ChangeDTO  true  "What changes; at least one of the two"
// @Success      204
// @Failure      400   {object}  libs.ErrResponse  "Neither paused nor place, or a place below 0"
// @Failure      404   {object}  libs.ErrResponse  "The arrow downloads nothing"
// @Router       /runtime/{ns}/download [patch]
func (h *Handlers) ChangeDownload(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	var change download.ChangeDTO
	if err := c.ShouldBindJSON(&change); err != nil || !change.IsUsable() {
		libs.WriteErr(c, http.StatusBadRequest, "body must be a json object with paused, a place of 0 or more, or both", string(ns))
		return
	}
	if err := h.svc.ChangeDownload(c.Request.Context(), ns, domainRuntime.DownloadChange(change)); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteMutationOK(c, http.StatusNoContent, string(ns))
}

// @Summary      Cancel a download
// @Tags         runtime
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      204
// @Failure      404  {object}  libs.ErrResponse  "The arrow downloads nothing"
// @Router       /runtime/{ns}/download [delete]
func (h *Handlers) CancelDownload(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if err := h.svc.CancelDownload(c.Request.Context(), ns); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteMutationOK(c, http.StatusNoContent, string(ns))
}

// @Summary      Get runtime
// @Description  Returns the current runtime state for an arrow, including the active execution and the last completed return. settling is true while an update has not committed yet, even after its steps ended. Use the WebSocket upgrade on the same route to stream updates instead.
// @Tags         runtime
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=apidto.ArrowRuntimeDTO}
// @Failure      404  {object}  libs.ErrResponse  "Arrow not found"
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /runtime/{ns} [get]
func (h *Handlers) Get(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))

	rt, err := h.svc.GetRuntime(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	if rt == nil {
		libs.WriteFailure(c, apperrors.ErrNotFound, string(ns))
		return
	}
	libs.WriteQueryOK(c, h.runtimeDTO(*rt))
}

// @Summary      List runtimes
// @Description  Returns the current runtime state of every arrow in the catalog. Arrows that have never been installed report state "absent". settling marks an arrow whose update has not committed yet, even after its steps ended. Use the WebSocket upgrade on the same route to stream updates instead.
// @Tags         runtime
// @Produce      json
// @Success      200  {object}  libs.QueryResponse{data=[]apidto.ArrowRuntimeDTO}
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /runtime [get]
func (h *Handlers) List(
	c *gin.Context,
) {
	runtimes, err := h.svc.ListRuntimes(c.Request.Context())
	if err != nil {
		libs.WriteFailure(c, err, "")
		return
	}

	dtos := make([]apidto.ArrowRuntimeDTO, 0, len(runtimes))
	for _, rt := range runtimes {
		dtos = append(dtos, h.runtimeDTO(rt))
	}
	libs.WriteQueryOK(c, dtos)
}

func (h *Handlers) runtimeDTO(rt domainRuntime.ArrowRuntime) apidto.ArrowRuntimeDTO {
	out := apidto.ArrowRuntimeDTOFrom(rt)
	out.Settling = h.svc.Settling(rt.Ref)
	return out
}

// @Summary      Read what a method printed
// @Description  Answers what the newest run of a method printed, normal and error output together, from the offset since on, or without since the newest 256 KB. next is the offset to go on from. reset is true when what since meant is gone, because the output was cut or another run began: the oldest text that is there is answered then. running says whether that run still goes on. execution_id is the id of that run, the one last_return has when it is over; it is left out for a text from before there was this field. Values of variables the manifest declares sensitive are replaced. With a WebSocket upgrade the output is followed: `output` messages, then one `ended`.
// @Tags         runtime
// @Produce      json
// @Param        ns      path   string   true   "Arrow namespace"
// @Param        method  query  string   false  "Method name (install | uninstall | execute | stop | update | <custom>)"  default(execute)
// @Param        since   query  integer  false  "Offset to read from; the newest text without it"
// @Success      200     {object}  libs.QueryResponse{data=output.DTO}
// @Failure      400     {object}  libs.ErrResponse  "since is invalid"
// @Failure      404     {object}  libs.ErrResponse  "Arrow not found, or the method has no output"
// @Failure      500     {object}  libs.ErrResponse  "Internal error"
// @Router       /runtime/{ns}/output [get]
func (h *Handlers) ReadOutput(
	c *gin.Context,
) {
	since, ok := sinceOf(c)
	if !ok {
		return
	}
	printed, err := h.svc.ReadOutput(c.Request.Context(), domain.Namespace(c.Param("ns")), outputMethodOf(c), since, false)
	if err != nil {
		libs.WriteFailure(c, err, c.Param("ns"))
		return
	}
	libs.WriteQueryOK(c, output.DTOFrom(c.DefaultQuery("method", "execute"), printed))
}

func (h *Handlers) FollowOutput(
	c *gin.Context,
) {
	since, ok := sinceOf(c)
	if !ok {
		return
	}
	ns, method := domain.Namespace(c.Param("ns")), outputMethodOf(c)
	printed, err := h.svc.ReadOutput(c.Request.Context(), ns, method, since, false)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	conn, err := middleware.Upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()

	ctx := untilGone(c.Request.Context(), conn)
	err = send(conn, output.EventDTOFrom(printed))
	for err == nil && (printed.Running || printed.Text != "") {
		printed, err = h.svc.ReadOutput(ctx, ns, method, printed.Next, true)
		if err == nil && (printed.Text != "" || printed.Reset) {
			err = send(conn, output.EventDTOFrom(printed))
		}
	}
	if err == nil {
		_ = send(conn, output.EventDTO{Event: output.EventEnded})
	}
}

func sinceOf(
	c *gin.Context,
) (int64, bool) {
	raw, isGiven := c.GetQuery("since")
	if !isGiven {
		return newestOutput, true
	}
	since, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || since < 0 {
		libs.WriteErr(c, http.StatusBadRequest, "since must be an offset", c.Param("ns"))
		return 0, false
	}
	return since, true
}

func outputMethodOf(
	c *gin.Context,
) string {
	switch method := c.DefaultQuery("method", "execute"); method {
	case "install", "uninstall", "execute", "stop", "update":
		return "_" + method
	default:
		return method
	}
}

func untilGone(
	ctx context.Context,
	conn *websocket.Conn,
) context.Context {
	ctx, leave := context.WithCancel(ctx)
	conn.SetReadLimit(followReadLimit)
	stillThere := func(string) error { return conn.SetReadDeadline(time.Now().Add(2 * followPingEvery)) }
	conn.SetPongHandler(stillThere)
	_ = stillThere("")
	go ping(ctx, conn)
	go func() {
		defer leave()
		for {
			if _, _, err := conn.NextReader(); err != nil {
				return
			}
		}
	}()
	return ctx
}

func ping(
	ctx context.Context,
	conn *websocket.Conn,
) {
	for tick.Pause(ctx, followPingEvery) {
		_ = conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(followWriteTimeout))
	}
}

func send(
	conn *websocket.Conn,
	event output.EventDTO,
) error {
	_ = conn.SetWriteDeadline(time.Now().Add(followWriteTimeout))
	return conn.WriteJSON(event)
}
