package arrows

import (
	"cmp"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/disk"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/switching"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Handlers struct {
	svc usecases.ArrowUsecase
}

func New(svc usecases.ArrowUsecase) *Handlers {
	return &Handlers{svc: svc}
}

func validNamespace(
	c *gin.Context,
	ns domain.Namespace,
) bool {
	err := ns.Validate()
	if err == nil {
		return true
	}
	libs.WriteFailure(c, fmt.Errorf("%w: %w", apperrors.ErrInvalidNamespace, err), string(ns))
	return false
}

// @Summary      Register arrow
// @Description  Registers an arrow by its namespace. The ref after @ is the selector the row tracks; a refless namespace follows the repository's default channel. The request takes no body.
// @Tags         arrows
// @Param        ns    path  string  true  "Arrow namespace (e.g. github.com/user/repo@v1.0.0)"
// @Success      201  {object}  libs.MutationResponse  "Arrow registered"
// @Failure      400  {object}  libs.ErrResponse       "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse       "Manifest not found"
// @Failure      409  {object}  libs.ErrResponse       "A concurrent registration of the same identity won the race (re-registering is otherwise idempotent, 201), or another identity's workdir occupies this identity's path"
// @Failure      500  {object}  libs.ErrResponse       "Internal error"
// @Router       /arrow/{ns} [post]
func (h *Handlers) Add(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	if err := h.svc.Add(c.Request.Context(), ns); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteMutationOK(c, http.StatusCreated, string(ns))
}

// @Summary      Adopt installed arrow
// @Description  Registers the arrow under the identity POST /arrow/{ns} would file it under (the ref after @ is the selector; a refless namespace follows the repository's default channel), recording it as already installed at resolved_ref instead of at what the selector points at now. For a client that installed itself and announces the build it actually runs, so the next version check offers the update that build needs. resolved_ref must be a tag or branch the repository holds and one the selector could resolve to: a member of the channel, a tag the constraint matches, the pin's own ref, or a ref at the commit. Re-adopting the same state writes nothing; adopting another state moves the row in place. The row is marked user-installed. Adopt declares the catalog state only and leaves the runtime untouched: a client that also needs the arrow's installed state detected (its preinstalled probe) must POST /arrow/{ns} first and then call /adopt.
// @Tags         arrows
// @Accept       json
// @Param        ns    path  string                   true  "Arrow namespace (e.g. github.com/user/repo@stable)"
// @Param        body  body  apidto.AdoptRequestDTO   true  "The ref the caller has installed"
// @Success      201  {object}  libs.MutationResponse  "Arrow adopted, or already at the declared state"
// @Failure      400  {object}  libs.ErrResponse       "Invalid namespace, a body that is not JSON, a missing resolved_ref, or a ref the selector could never resolve to"
// @Failure      404  {object}  libs.ErrResponse       "Repository or ref not found"
// @Failure      409  {object}  libs.ErrResponse       "A concurrent registration of the same identity won the race"
// @Failure      422  {object}  libs.ErrResponse       "Invalid manifest at the declared ref"
// @Failure      500  {object}  libs.ErrResponse       "Internal error"
// @Failure      502  {object}  libs.ErrResponse       "Repository unreachable"
// @Router       /arrow/{ns}/adopt [post]
func (h *Handlers) AdoptInstalled(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}

	var req apidto.AdoptRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		libs.WriteErr(c, http.StatusBadRequest, "body must be a json object with a resolved_ref field", string(ns))
		return
	}
	if strings.TrimSpace(req.ResolvedRef) == "" {
		libs.WriteErr(c, http.StatusBadRequest, "field resolved_ref is required", string(ns))
		return
	}

	if err := h.svc.AdoptInstalled(c.Request.Context(), ns, req.ResolvedRef); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteMutationOK(c, http.StatusCreated, string(ns))
}

// @Summary      Update arrow
// @Description  Re-checks the arrow's selector against its repository. A row nothing is installed from advances to the available ref at once and reports its dependency changes; an installed row keeps its version and reports the ref in `available`, which the runtime update moves it to. `available` is absent when the row is current. The request takes no body.
// @Tags         arrows
// @Produce      json
// @Param        ns    path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.MutationResultResponse{data=apidto.UpdateResultDTO}  "Update result"
// @Failure      400  {object}  libs.ErrResponse       "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse       "Arrow not found"
// @Failure      409  {object}  libs.ErrResponse       "Another identity's workdir occupies this identity's path"
// @Failure      500  {object}  libs.ErrResponse       "Internal error"
// @Router       /arrow/{ns} [patch]
func (h *Handlers) Update(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	result, err := h.svc.Update(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteMutationResult(c, http.StatusOK, string(ns), apidto.UpdateResultDTOFrom(result))
}

// @Summary      Switch arrow to another version
// @Description  Makes the arrow follow another selector of its repository: a channel, a constraint, a tag, a branch or a commit. The arrow gets its new name with its folder and its last run, and is then updated to the release the selector points at. The answer comes once that update began (202), or once the row was exchanged when nothing was installed (200), and names the new row. When the update cannot begin or fails, the arrow keeps the new name with the old version, and asking again tries the update again; namespace in the answer is always the row the arrow has now. The switch goes on when the client leaves.
// @Tags         arrows
// @Accept       json
// @Produce      json
// @Param        ns    path  string                true  "Arrow namespace (e.g. github.com/user/repo@stable)"
// @Param        body  body  switching.RequestDTO  true  "The selector to follow, and values for the new version's variables"
// @Success      200  {object}  libs.MutationResponse  "The row was exchanged and nothing is installed"
// @Success      202  {object}  libs.MutationResponse  "The update to the new version began"
// @Failure      400  {object}  libs.ErrResponse       "Invalid namespace, a body that is not JSON, a missing selector, one that names nothing the repository has, or a reserved variable"
// @Failure      404  {object}  libs.ErrResponse       "The arrow is not in the library, or the version cannot be found"
// @Failure      409  {object}  libs.ErrResponse       "The new version is installed already, or both folders have files"
// @Failure      422  {object}  libs.ErrResponse       "The arrow is not at rest, other arrows depend on it, a program uses its folder, or the new version has no target for this platform or misses a value"
// @Failure      500  {object}  libs.ErrResponse       "Internal error"
// @Failure      502  {object}  libs.ErrResponse       "Repository unreachable"
// @Router       /arrow/{ns}/switch [post]
func (h *Handlers) Switch(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	var req switching.RequestDTO
	err := c.ShouldBindJSON(&req)
	selector := strings.TrimSpace(req.Selector)
	if err != nil || selector == "" {
		libs.WriteErr(c, http.StatusBadRequest, "body must be a json object with a selector field", string(ns))
		return
	}
	row, updating, err := h.svc.Switch(c.Request.Context(), ns, selector, req.Variables)
	if err != nil {
		libs.WriteFailure(c, err, string(cmp.Or(row, ns)))
		return
	}
	status := http.StatusAccepted
	if !updating {
		status = http.StatusOK
	}
	libs.WriteMutationOK(c, status, string(row))
}

// @Summary      Remove arrow
// @Description  Deregisters an arrow, addressed by the namespace it was registered under (bare or versioned).
// @Tags         arrows
// @Param        ns   path  string  true  "Arrow namespace (bare or versioned, e.g. github.com/user/repo@v1.0.0)"
// @Success      200  {object}  libs.MutationResponse  "Arrow removed"
// @Failure      404  {object}  libs.ErrResponse       "Arrow not found"
// @Failure      500  {object}  libs.ErrResponse       "Internal error"
// @Router       /arrow/{ns} [delete]
func (h *Handlers) Remove(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if err := h.svc.Remove(c.Request.Context(), ns); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteMutationOK(c, http.StatusOK, string(ns))
}

// @Summary      List arrows
// @Description  Returns all registered arrows. Use the WebSocket upgrade to stream real-time updates instead.
// @Tags         arrows
// @Produce      json
// @Param        user_installed  query  boolean  false  "Filter by user-installed flag"
// @Success      200  {object}  libs.QueryResponse{data=[]apidto.ArrowListItemDTO}
// @Failure      500  {object}  libs.ErrResponse
// @Router       /arrow [get]
func (h *Handlers) List(
	c *gin.Context,
) {
	var userInstalled *bool
	if param := c.Query("user_installed"); param != "" {
		v := param == "true"
		userInstalled = &v
	}
	items, err := h.svc.List(c.Request.Context(), userInstalled)
	if err != nil {
		libs.WriteFailure(c, err, "")
		return
	}
	dtos := make([]apidto.ArrowListItemDTO, 0, len(items))
	for _, item := range items {
		dtos = append(dtos, apidto.ArrowListItemDTOFrom(item))
	}
	libs.WriteQueryOK(c, dtos)
}

// @Summary      Get arrow detail
// @Description  Returns detailed information for an arrow including current state, active run, and last return. An uncatalogued namespace resolves live, the same way the manifest and readme endpoints do, and reports state "absent". Use the WebSocket upgrade to stream live updates.
// @Tags         arrows
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=apidto.ArrowDetailDTO}
// @Failure      400  {object}  libs.ErrResponse  "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse
// @Failure      422  {object}  libs.ErrResponse
// @Failure      502  {object}  libs.ErrResponse
// @Failure      500  {object}  libs.ErrResponse
// @Router       /arrow/{ns} [get]
func (h *Handlers) GetDetail(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	detail, err := h.svc.GetDetail(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, apidto.ArrowDetailDTOFrom(detail))
}

// @Summary      Measure an arrow's folder
// @Description  Counts the bytes and files of the arrow's own folder and of the apps moved from it to Applications now and answers with the result. Nothing is stored: the usage on the arrow detail changes after an install, an update or an adoption.
// @Tags         arrows
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=disk.UsageDTO}
// @Failure      400  {object}  libs.ErrResponse  "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse
// @Failure      422  {object}  libs.ErrResponse  "The arrow is not installed"
// @Failure      500  {object}  libs.ErrResponse
// @Router       /arrow/{ns}/usage [get]
func (h *Handlers) MeasureUsage(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	usage, err := h.svc.MeasureUsage(c.Request.Context(), ns)
	if c.Request.Context().Err() != nil {
		c.Abort()
		return
	}
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, disk.UsageDTOFrom(&usage))
}

// @Summary      Get arrow manifest
// @Description  Returns the manifest as its author wrote it (metadata, variables, netbridge, targets, readme). Quiver's own bookkeeping for the row (selector, resolved and available refs) is on the arrow detail, not here.
// @Tags         arrows
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=apidto.ArrowManifestDTO}
// @Failure      400  {object}  libs.ErrResponse  "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse
// @Failure      422  {object}  libs.ErrResponse
// @Failure      502  {object}  libs.ErrResponse
// @Failure      500  {object}  libs.ErrResponse
// @Router       /arrow/{ns}/manifest [get]
func (h *Handlers) GetManifest(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	result, err := h.svc.GetManifest(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, apidto.ArrowManifestDTOFrom(result))
}

// @Summary      Get arrow readme
// @Description  Returns the prose surrounding the fenced manifest block when the arrow is delivered as ARROW.md. 404 if the arrow was delivered as arrow.yaml or carries no readme.
// @Tags         arrows
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=apidto.ArrowReadmeDTO}
// @Failure      400  {object}  libs.ErrResponse  "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse
// @Failure      422  {object}  libs.ErrResponse
// @Failure      502  {object}  libs.ErrResponse
// @Failure      500  {object}  libs.ErrResponse
// @Router       /arrow/{ns}/readme [get]
func (h *Handlers) GetReadme(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	result, err := h.svc.GetReadme(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, apidto.ArrowReadmeDTOFrom(ns, result))
}

// @Summary      Get arrow dependents
// @Description  Returns the namespaces of arrows that declare a dependency on this arrow, across all installed versions pointing at it.
// @Tags         arrows
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=apidto.ArrowDependentsDTO}
// @Failure      404  {object}  libs.ErrResponse
// @Failure      500  {object}  libs.ErrResponse
// @Router       /arrow/{ns}/dependents [get]
func (h *Handlers) GetDependents(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	dependents, err := h.svc.GetDependents(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, apidto.ArrowDependentsDTOFrom(ns, dependents))
}

// @Summary      Get arrow dependencies
// @Description  Returns the transitive dependency plan for this arrow, resolved from its manifest's tools and services, in dependency-first order.
// @Tags         arrows
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=apidto.ArrowDependenciesDTO}
// @Failure      400  {object}  libs.ErrResponse  "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse
// @Failure      500  {object}  libs.ErrResponse
// @Router       /arrow/{ns}/dependencies [get]
func (h *Handlers) GetDependencies(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	plan, err := h.svc.GetDependencies(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, apidto.ArrowDependenciesDTOFrom(ns, plan))
}

// @Summary      List arrow channels
// @Description  Buckets every tag the arrow's repository publishes into its release channel, plus the repository's default branch.
// @Tags         arrows
// @Produce      json
// @Param        ns   path  string  true  "Arrow namespace"
// @Success      200  {object}  libs.QueryResponse{data=apidto.ChannelListDTO}  "Channels"
// @Failure      400  {object}  libs.ErrResponse  "Invalid namespace"
// @Failure      404  {object}  libs.ErrResponse  "Arrow not found"
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Router       /arrow/{ns}/channels [get]
func (h *Handlers) ListChannels(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	channels, err := h.svc.ListChannels(c.Request.Context(), ns)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	libs.WriteQueryOK(c, apidto.ChannelListDTOFrom(channels))
}

// @Summary      Seed arrow manifest
// @Description  Accepts a raw YAML manifest in the request body, stores it in the registry, and registers the arrow. Use this to publish a new arrow from a local manifest file.
// @Tags         arrows
// @Accept       application/x-yaml
// @Param        ns    path  string  true   "Arrow namespace"
// @Param        body  body  string  true   "Raw YAML manifest"
// @Success      201   {object}  libs.MutationResponse  "Manifest seeded and arrow registered"
// @Failure      400   {object}  libs.ErrResponse       "Failed to read body, or a namespace without a ref or with an empty ref component"
// @Failure      409   {object}  libs.ErrResponse       "A concurrent registration of the same identity won the race"
// @Failure      422   {object}  libs.ErrResponse       "Invalid manifest"
// @Failure      500   {object}  libs.ErrResponse       "Internal error"
// @Router       /arrow/{ns}/manifest [post]
func (h *Handlers) Seed(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		libs.WriteErr(c, http.StatusBadRequest, "failed to read body", string(ns))
		return
	}

	if err := h.svc.Seed(c.Request.Context(), ns, body); err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}

	libs.WriteMutationOK(c, http.StatusCreated, string(ns))
}

// @Summary      Validate arrow manifest
// @Description  Parses and validates a raw YAML manifest. Returns validation errors and platform compatibility without writing anything to the registry.
// @Tags         arrows
// @Accept       application/x-yaml
// @Produce      json
// @Param        ns    path  string  true  "Arrow namespace"
// @Param        body  body  string  true  "Raw YAML manifest"
// @Success      200   {object}  libs.QueryResponse{data=apidto.ValidationResultDTO}  "Manifest is valid"
// @Failure      400   {object}  libs.ErrResponse                                     "Failed to read body"
// @Failure      422   {object}  libs.QueryResponse{data=apidto.ValidationResultDTO}  "Manifest has validation errors"
// @Failure      500   {object}  libs.ErrResponse                                  "Internal error"
// @Router       /arrow/{ns}/manifest/validate [post]
func (h *Handlers) Validate(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		libs.WriteErr(c, http.StatusBadRequest, "failed to read body", string(ns))
		return
	}

	result, err := h.svc.ValidateManifest(c.Request.Context(), body)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}

	dto := apidto.ValidationResultDTOFrom(result)
	if !result.Valid {
		libs.WriteQueryWithStatus(c, http.StatusUnprocessableEntity, dto)
		return
	}
	libs.WriteQueryOK(c, dto)
}
