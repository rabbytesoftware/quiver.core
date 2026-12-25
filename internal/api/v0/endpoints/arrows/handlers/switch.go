package arrows

import (
	"cmp"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/switching"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

// @Summary      Switch arrow to another version
// @Description  Makes an installed arrow follow another selector in place: a channel, a constraint, a tag, a branch or a commit of the same repository. The row gets a new name (app@stable becomes app@nightly) and keeps its folder, ports, output and history. The switch is a job of the download queue: the 202 carries data.job_id, and asking for the same switch again before the job ends answers with the same one. The new version's update steps run, or its install steps when it has none. An arrow that is only in the library is renamed at once and answers 200. Every rule is asked again when the job's turn comes; a refusal then fails the job with the same code and changes nothing.
// @Tags         arrows
// @Accept       json
// @Produce      json
// @Param        ns    path  string                true  "Arrow namespace (e.g. github.com/user/repo@stable)"
// @Param        body  body  switching.RequestDTO  true  "The selector to follow, and values for the new version's variables"
// @Success      200  {object}  libs.MutationResponse                                        "Nothing was installed: the row has its new name"
// @Success      202  {object}  libs.MutationResultResponse{data=download.AcceptedJobDTO}  "The switch is in the download queue"
// @Failure      400  {object}  libs.ErrResponse  "Invalid namespace, a body that is not JSON, a selector that names nothing the repository has, or a reserved variable"
// @Failure      404  {object}  libs.ErrResponse  "The arrow is not in the library, or the version it would go to cannot be found"
// @Failure      409  {object}  libs.ErrResponse  "The new name is already in the library"
// @Failure      422  {object}  libs.ErrResponse  "arrow_running, method_running, version_needed (another arrow names this version), state_violation (the arrow is busy), or what an update is refused for: a missing value, a port that is taken, no target for this platform"
// @Failure      500  {object}  libs.ErrResponse  "Internal error"
// @Failure      502  {object}  libs.ErrResponse  "Repository unreachable"
// @Router       /arrow/{ns}/switch [post]
func (h *Handlers) Switch(
	c *gin.Context,
) {
	ns := domain.Namespace(c.Param("ns"))
	if !validNamespace(c, ns) {
		return
	}
	req := switching.RequestDTO{}
	if err := c.ShouldBindJSON(&req); err != nil {
		libs.WriteErr(c, http.StatusBadRequest, "body must be a json object with a selector field", string(ns))
		return
	}
	selector := strings.TrimSpace(req.Selector)
	if selector == "" {
		libs.WriteErr(c, http.StatusBadRequest, "field selector is required", string(ns))
		return
	}
	job, queued, err := h.svc.Switch(c.Request.Context(), ns, selector, req.Variables)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}
	if !queued {
		libs.WriteMutationOK(c, http.StatusOK, string(cmp.Or(job.SwitchTo, job.Namespace)))
		return
	}
	libs.WriteMutationResult(c, http.StatusAccepted, string(ns), download.AcceptedJobDTO{JobID: job.ID})
}
