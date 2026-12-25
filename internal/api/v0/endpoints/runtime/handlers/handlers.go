package handlers

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/stopping"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Handlers struct {
	svc    usecases.RuntimeUsecase
	output usecases.OutputUsecase
}

func New(
	svc usecases.RuntimeUsecase,
	output usecases.OutputUsecase,
) *Handlers {
	return &Handlers{svc: svc, output: output}
}

// @Summary      Execute method
<<<<<<< HEAD
// @Description  Triggers a lifecycle method on an arrow (install, uninstall, execute, stop, update, or any custom method defined in the manifest). _install, _update, _stop and _uninstall mean the same as without the underscore. Returns 202 Accepted immediately when work started; progress is streamed via WebSocket. An install or an update becomes a job of the download queue: the 202 carries data.job_id, and asking again before that job ends answers with the same one. Returns 200 when there was nothing to do (install of an installed arrow, update of an arrow with nothing newer): no runtime event follows.
=======
// @Description  Triggers a lifecycle method on an arrow (install, uninstall, execute, stop, update, or any custom method defined in the manifest). Returns 202 Accepted immediately when work started; progress is streamed via WebSocket. An install or an update becomes a job of the download queue: the 202 carries data.job_id, and asking again before that job ends answers with the same one. Returns 200 when there was nothing to do (install of an installed arrow, update of an arrow with nothing newer): no runtime event follows. An uninstall removes the arrow's extensions first and answers when the arrow itself begins to uninstall.
>>>>>>> 0bde1c23
// @Tags         runtime
// @Accept       json
// @Param        ns      path  string                          true   "Arrow namespace"
// @Param        method  path  string                          true   "Method name (install | uninstall | execute | stop | update | <custom>)"
// @Param        body    body  apidto.ExecuteMethodRequestDTO  false  "Optional variables"
// @Success      200     {object}  libs.MutationResponse             "No-op: already installed, or nothing newer to update to"
// @Success      202     {object}  libs.MutationResultResponse{data=download.AcceptedJobDTO}  "Method accepted. An install and an update answer with their job. A stop answers with data.steps_skipped instead: whether its stop steps were skipped, because neither the arrow's folder nor what the run recorded of it could be used"
// @Failure      400     {object}  libs.ErrResponse                  "Invalid request, or a reserved variable was set"
// @Failure      404     {object}  libs.ErrResponse                  "Arrow not found"
// @Failure      409     {object}  libs.ErrResponse                  "Arrow already running, a cyclic dependency, or another identity's workdir occupies this identity's path (no step runs)"
<<<<<<< HEAD
// @Failure      422     {object}  libs.ErrResponse                  "State violation, a service of the arrow could not be started, the arrow installed no app to start (no_app), a port number that was asked for is already in use, or download_already_installing: an uninstall while a download job still installs or records the arrow"
=======
// @Failure      422     {object}  libs.ErrResponse                  "State violation, a service of the arrow could not be started, a port number that was asked for is already in use, or download_already_installing: an uninstall while a download job still installs or records the arrow. For extensions extension_parent_missing, extension_not_accepted or extension_removal_failed"
>>>>>>> 0bde1c23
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

	switch method {
	case "_install", "install":
		h.enqueue(c, ns, req.Variables, h.svc.Install)
	case "_update", "update":
		h.enqueue(c, ns, req.Variables, h.svc.Update)
	case "_stop", "stop":
		h.stop(c, ns)
	default:
		h.begin(c, ns, method, req.Variables)
	}
}

func (h *Handlers) enqueue(
	c *gin.Context,
	ns domain.Namespace,
	variables map[string]string,
	ask func(
		ctx context.Context,
		ns domain.Namespace,
		variables map[string]string,
	) (job downloadjob.Job, queued bool, err error),
) {
	job, queued, err := ask(c.Request.Context(), ns, variables)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	if !queued {
		libs.WriteMutationOK(c, http.StatusOK, string(ns))
		return
	}
	libs.WriteMutationResult(c, http.StatusAccepted, string(ns), download.AcceptedJobDTO{JobID: job.ID})
}

func (h *Handlers) begin(
	c *gin.Context,
	ns domain.Namespace,
	method string,
	variables map[string]string,
) {
	if err := h.run(c.Request.Context(), ns, method, variables); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteMutationOK(c, http.StatusAccepted, string(ns))
}

func (h *Handlers) run(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	variables map[string]string,
) error {
	switch method {
	case "_uninstall", "uninstall":
		return h.svc.Uninstall(ctx, ns, variables)
	case "execute":
		return h.svc.Execute(ctx, ns, domain.MethodExecute, variables)
	}
	return h.svc.Execute(ctx, ns, method, variables)
}

func (h *Handlers) stop(
	c *gin.Context,
	ns domain.Namespace,
) {
	ctx := c.Request.Context()
	if err := h.svc.Stop(ctx, ns); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	rt, err := h.svc.GetRuntime(ctx, ns)
	if err != nil || rt == nil {
		slog.WarnContext(ctx, "stop: read what became of its steps", "ns", ns, "err", err)
		libs.WriteMutationOK(c, http.StatusAccepted, string(ns))
		return
	}
	libs.WriteMutationResult(c, http.StatusAccepted, string(ns), stopping.Result{StepsSkipped: rt.HasSkippedSteps()})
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

// @Summary      Read output
// @Description  Returns what the last run of a method printed, normal and error output together, in the order it was written. Without method, the last run of execute. Use the WebSocket upgrade on the same route to follow a run while it prints.
// @Tags         runtime
// @Produce      json
// @Param        ns      path   string  true   "Arrow namespace"
// @Param        method  query  string  false  "Method name (default execute)"
// @Param        tail    query  int     false  "How many of the last lines (default 200, at most 5000)"
// @Success      200     {object}  libs.QueryResponse{data=outputdto.DTO}
// @Failure      404     {object}  libs.ErrResponse  "Arrow not found, or the method never ran (output_not_found)"
// @Failure      500     {object}  libs.ErrResponse  "Internal error"
// @Router       /runtime/{ns}/output [get]
func (h *Handlers) Output(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	asked := outputdto.RequestFrom(c.Query("method"), c.Query("tail"))

	read, err := h.output.Read(c.Request.Context(), ns, asked.Method, asked.Lines)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, outputdto.DTOFrom(read))
}

func (h *Handlers) runtimeDTO(rt domainRuntime.ArrowRuntime) apidto.ArrowRuntimeDTO {
	out := apidto.ArrowRuntimeDTOFrom(rt)
	out.Settling = h.svc.Settling(rt.Ref)
	return out
}
