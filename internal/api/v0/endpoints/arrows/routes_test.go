package arrows

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func stubWS(c *gin.Context) { c.Status(http.StatusOK) }

func TestRegister_MountsAllRoutes(t *testing.T) {
	svc := &mocks.ArrowService{
		GetDetailResult: &models.ArrowDetailDTO{
			Namespace: domain.Namespace("github.com/user/repo"),
			Name:      "Test",
			State:     domain.ArrowStateReady,
		},
	}

	r := gin.New()
	r.UseRawPath = true
	r.UnescapePathValues = true
	Register(r.Group(""), svc, stubWS)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/arrow/github.com%2Fuser%2Frepo"},
		{http.MethodPatch, "/arrow/github.com%2Fuser%2Frepo"},
		{http.MethodDelete, "/arrow/github.com%2Fuser%2Frepo"},
		{http.MethodGet, "/arrow"},
		{http.MethodGet, "/arrow/github.com%2Fuser%2Frepo"},
		{http.MethodGet, "/arrow/github.com%2Fuser%2Frepo/manifest"},
		{http.MethodGet, "/arrow/github.com%2Fuser%2Frepo/readme"},
		{http.MethodGet, "/arrow/github.com%2Fuser%2Frepo/dependents"},
		{http.MethodGet, "/arrow/github.com%2Fuser%2Frepo/dependencies"},
		{http.MethodGet, "/arrow/github.com%2Fuser%2Frepo/channels"},
		{http.MethodPost, "/arrow/github.com%2Fuser%2Frepo/adopt"},
	}

	for _, tc := range routes {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		r.ServeHTTP(w, req)
		assert.NotEqual(t, http.StatusNotFound, w.Code, "%s %s should not 404", tc.method, tc.path)
	}
}
