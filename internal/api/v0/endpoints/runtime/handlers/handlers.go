package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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
// @Failure      422     {object}  libs.ErrResponse                  "State violation, e.g. an update while the previous one is still settling, a service of the arrow could not be started, the arrow installed no app to start (no_app), or a port number that was asked for is already in use"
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
