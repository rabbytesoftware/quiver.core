package arrows_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	arrows "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/arrows/handlers"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

const encodedNS = "/v0/arrow/github.com%2Fuser%2Frepo"

func setup(svc *mocks.ArrowService) (*arrows.Handlers, *gin.Engine) {
	h := arrows.New(svc)
	r := gin.New()
	r.UseRawPath = true
	r.UnescapePathValues = true
	r.POST("/v0/arrow/:ns", h.Add)
	r.PATCH("/v0/arrow/:ns", h.Update)
	r.DELETE("/v0/arrow/:ns", h.Remove)
	r.GET("/v0/arrow", h.List)
	r.GET("/v0/arrow/:ns", h.GetDetail)
	r.GET("/v0/arrow/:ns/manifest", h.GetManifest)
	r.GET("/v0/arrow/:ns/readme", h.GetReadme)
	r.GET("/v0/arrow/:ns/dependents", h.GetDependents)
	r.GET("/v0/arrow/:ns/dependencies", h.GetDependencies)
	r.GET("/v0/arrow/:ns/channels", h.ListChannels)
	r.GET("/v0/arrow/:ns/usage", h.MeasureUsage)
	r.POST("/v0/arrow/:ns/manifest", h.Seed)
	r.POST("/v0/arrow/:ns/adopt", h.AdoptInstalled)
	r.POST("/v0/arrow/:ns/switch", h.Switch)
	r.POST("/v0/arrow/:ns/manifest/validate", h.Validate)
	return h, r
}

func TestAdd_Created(t *testing.T) {
	svc := &mocks.ArrowService{}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS, nil))
	assert.Equal(t, http.StatusCreated, w.Code)
	assertSuccess(t, w.Body.Bytes())
}

func TestAdd_ServiceError(t *testing.T) {
	svc := &mocks.ArrowService{AddErr: apperrors.ErrAlreadyExists}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS, nil))
	assert.Equal(t, http.StatusConflict, w.Code)
}

// The selector lives in the namespace alone; a request body is not read.
func TestAdd_SelectorComesFromThePath(t *testing.T) {
	testCases := []struct {
		name string
		path string
		want domain.Namespace
	}{
		{"refless stays refless", encodedNS, "github.com/user/repo"},
		{"the path selector is the identity", encodedNS + "@stable", "github.com/user/repo@stable"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mocks.ArrowService{}
			_, r := setup(svc)
			w := httptest.NewRecorder()
			body := bytes.NewBufferString(`{"channel":"beta"}`)
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, tc.path, body))
			assert.Equal(t, http.StatusCreated, w.Code)
			assert.Equal(t, []domain.Namespace{tc.want}, svc.AddCalls)
		})
	}
}

func TestUpdate_OK(t *testing.T) {
	svc := &mocks.ArrowService{}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, encodedNS, nil))
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestUpdate_ServiceError(t *testing.T) {
	svc := &mocks.ArrowService{UpdateErr: apperrors.ErrNotFound}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, encodedNS, nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestRemove_OK(t *testing.T) {
	svc := &mocks.ArrowService{}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/v0/arrow/github.com%2Fuser%2Frepo%40v1.0.0", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRemove_BareNamespace_Allowed(t *testing.T) {
	svc := &mocks.ArrowService{}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, encodedNS, nil))
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRemove_DependentsExist(t *testing.T) {
	svc := &mocks.ArrowService{RemoveErr: apperrors.ErrDependentsExist}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/v0/arrow/github.com%2Fuser%2Frepo%40v1.0.0", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestList_OK(t *testing.T) {
	svc := &mocks.ArrowService{
		ListResult: []models.ArrowListDTO{
			{
				Namespace: domain.Namespace("github.com/user/repo"),
				Name:      "Test",
				Versions: []models.InstalledVersionDTO{
					{Ref: "v1.0.0", State: domain.ArrowStateReady},
				},
			},
		},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/arrow", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Success bool `json:"success"`
		Data    []struct {
			Namespace string `json:"namespace"`
			Name      string `json:"name"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.True(t, env.Success)
	require.Len(t, env.Data, 1)
	assert.Equal(t, "github.com/user/repo", env.Data[0].Namespace)
}

func TestList_ServiceError(t *testing.T) {
	svc := &mocks.ArrowService{ListErr: apperrors.ErrFetchFailed}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/arrow", nil))
	assert.Equal(t, http.StatusBadGateway, w.Code)
}

func TestList_UserInstalled_NilWhenAbsent(t *testing.T) {
	svc := &mocks.ArrowService{}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/arrow", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Nil(t, svc.ListUserInstalledArg)
}

func TestList_UserInstalled_TrueParam(t *testing.T) {
	svc := &mocks.ArrowService{}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/arrow?user_installed=true", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	require.NotNil(t, svc.ListUserInstalledArg)
	assert.True(t, *svc.ListUserInstalledArg)
}

func TestList_UserInstalled_FalseParam(t *testing.T) {
	svc := &mocks.ArrowService{}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/arrow?user_installed=false", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	require.NotNil(t, svc.ListUserInstalledArg)
	assert.False(t, *svc.ListUserInstalledArg)
}

func TestGetDetail_OK(t *testing.T) {
	svc := &mocks.ArrowService{
		GetDetailResult: &models.ArrowDetailDTO{
			Namespace: domain.Namespace("github.com/user/repo"),
			Name:      "Test",
			State:     domain.ArrowStateReady,
		},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS, nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Data struct {
			Namespace string `json:"namespace"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, "github.com/user/repo", env.Data.Namespace)
}

func TestGetDetail_NotFound(t *testing.T) {
	svc := &mocks.ArrowService{GetDetailErr: apperrors.ErrNotFound}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS, nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetManifest_OK(t *testing.T) {
	svc := &mocks.ArrowService{
		GetManifestResult: &models.ArrowManifestDTO{
			Namespace:   domain.Namespace("github.com/user/repo"),
			Name:        "Test",
			Description: "A test arrow",
		},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/manifest", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Data struct {
			Namespace string `json:"namespace"`
			Name      string `json:"name"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, "github.com/user/repo", env.Data.Namespace)
	assert.Equal(t, "Test", env.Data.Name)
}

func TestGetManifest_NotFound(t *testing.T) {
	svc := &mocks.ArrowService{GetManifestErr: apperrors.ErrNotFound}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/manifest", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetManifest_InvalidNamespace(t *testing.T) {
	svc := &mocks.ArrowService{GetManifestErr: apperrors.ErrInvalidNamespace}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/manifest", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetReadme_OK(t *testing.T) {
	svc := &mocks.ArrowService{GetReadmeResult: "# Docs"}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/readme", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Data struct {
			Namespace string `json:"namespace"`
			Readme    string `json:"readme"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, "github.com/user/repo", env.Data.Namespace)
	assert.Equal(t, "# Docs", env.Data.Readme)
}

func TestGetReadme_NotFound(t *testing.T) {
	svc := &mocks.ArrowService{GetReadmeErr: apperrors.ErrNotFound}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/readme", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetReadme_InvalidNamespace(t *testing.T) {
	svc := &mocks.ArrowService{GetReadmeErr: apperrors.ErrInvalidNamespace}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/readme", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetDependents_OK(t *testing.T) {
	svc := &mocks.ArrowService{
		GetDependentsResult: []domain.Namespace{
			"github.com/user/parent-a@v1.0.0",
			"github.com/user/parent-b@v2.0.0",
		},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/dependents", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Data struct {
			Namespace  string   `json:"namespace"`
			Dependents []string `json:"dependents"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, "github.com/user/repo", env.Data.Namespace)
	assert.Equal(t, []string{
		"github.com/user/parent-a@v1.0.0",
		"github.com/user/parent-b@v2.0.0",
	}, env.Data.Dependents)
}

func TestGetDependents_NotFound(t *testing.T) {
	svc := &mocks.ArrowService{GetDependentsErr: apperrors.ErrNotFound}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/dependents", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetDependencies_OK(t *testing.T) {
	svc := &mocks.ArrowService{
		GetDependenciesResult: models.Plan{
			{Namespace: "github.com/user/tool-dep@v1.0.0", Type: domain.ToolDep},
			{Namespace: "github.com/user/service-dep@v2.0.0", Type: domain.ServiceDep},
		},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/dependencies", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Data struct {
			Namespace    string `json:"namespace"`
			Dependencies []struct {
				Namespace string `json:"namespace"`
				Type      string `json:"type"`
			} `json:"dependencies"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, "github.com/user/repo", env.Data.Namespace)
	require.Len(t, env.Data.Dependencies, 2)
	assert.Equal(t, "github.com/user/tool-dep@v1.0.0", env.Data.Dependencies[0].Namespace)
	assert.Equal(t, "tool", env.Data.Dependencies[0].Type)
	assert.Equal(t, "github.com/user/service-dep@v2.0.0", env.Data.Dependencies[1].Namespace)
	assert.Equal(t, "service", env.Data.Dependencies[1].Type)
}

func TestGetDependencies_NotFound(t *testing.T) {
	svc := &mocks.ArrowService{GetDependenciesErr: apperrors.ErrNotFound}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/dependencies", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestListChannels_OK(t *testing.T) {
	svc := &mocks.ArrowService{
		ListChannelsResult: []models.ChannelInfo{
			{Name: "rc", Kind: "ordered", Latest: "v1.5.0-rc2", Count: 2, Members: []string{"v1.5.0-rc2", "v1.5.0-rc1"}},
			{Name: "main", Kind: "pointer", Latest: "main"},
		},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/channels", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Data struct {
			Channels []struct {
				Name    string   `json:"name"`
				Kind    string   `json:"kind"`
				Latest  string   `json:"latest"`
				Count   int      `json:"count"`
				Members []string `json:"members"`
			} `json:"channels"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	require.Len(t, env.Data.Channels, 2)
	assert.Equal(t, "rc", env.Data.Channels[0].Name)
	assert.Equal(t, "ordered", env.Data.Channels[0].Kind)
	assert.Equal(t, []string{"v1.5.0-rc2", "v1.5.0-rc1"}, env.Data.Channels[0].Members)
	assert.Equal(t, "main", env.Data.Channels[1].Name)
	assert.Equal(t, "pointer", env.Data.Channels[1].Kind)
}

func TestListChannels_NotFound(t *testing.T) {
	svc := &mocks.ArrowService{ListChannelsErr: apperrors.ErrNotFound}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/channels", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetManifest_FetchFailed(t *testing.T) {
	svc := &mocks.ArrowService{GetManifestErr: apperrors.ErrFetchFailed}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, encodedNS+"/manifest", nil))
	assert.Equal(t, http.StatusBadGateway, w.Code)
}

func TestNamespace_PercentEncoded(t *testing.T) {
	var capturedNS domain.Namespace
	svc := &mocks.ArrowService{}
	h := arrows.New(svc)
	r := gin.New()
	r.UseRawPath = true
	r.UnescapePathValues = true
	r.GET("/v0/arrow/:ns", func(c *gin.Context) {
		capturedNS = domain.Namespace(c.Param("ns"))
		h.GetDetail(c)
	})
	svc.GetDetailResult = &models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo"),
		Name:      "Test",
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/arrow/github.com%2Fuser%2Frepo", nil))
	assert.Equal(t, domain.Namespace("github.com/user/repo"), capturedNS)
}

// --- Seed handler ---

func TestSeed_Created(t *testing.T) {
	_, r := setup(&mocks.ArrowService{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest", bytes.NewBufferString("manifest: arrow@v0"))
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusCreated, w.Code)
	assertSuccess(t, w.Body.Bytes())
}

func TestSeed_ServiceError_InvalidManifest(t *testing.T) {
	svc := &mocks.ArrowService{SeedErr: apperrors.ErrInvalidManifest}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest", bytes.NewBufferString("bad yaml"))
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

// A namespace with no ref is the caller's mistake, not the server's.
func TestSeed_ReflessNamespace_Returns400(t *testing.T) {
	svc := &mocks.ArrowService{SeedErr: apperrors.ErrInvalidNamespace}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest", bytes.NewBufferString("manifest: arrow@v0"))
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSeed_ServiceRejectsEmptyBody(t *testing.T) {
	svc := &mocks.ArrowService{SeedErr: apperrors.ErrInvalidManifest}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

// --- Validate handler ---

func TestValidate_ValidManifest_Returns200WithValidTrue(t *testing.T) {
	svc := &mocks.ArrowService{
		ValidateManifestResult: &models.ValidationResult{Valid: true},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest/validate", bytes.NewBufferString("manifest: arrow@v0"))
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			Valid  bool `json:"valid"`
			Errors []struct {
				Field string `json:"field"`
			} `json:"errors"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.True(t, body.Data.Valid)
	assert.Empty(t, body.Data.Errors)
}

func TestValidate_InvalidManifest_Returns422WithValidFalseAndErrors(t *testing.T) {
	svc := &mocks.ArrowService{
		ValidateManifestResult: &models.ValidationResult{
			Valid: false,
			Errors: []models.ValidationError{
				{Field: "lifecycle.install", Rule: "missing_pair", Message: "install requires uninstall"},
			},
		},
	}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest/validate", bytes.NewBufferString("manifest: arrow@v0"))
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Valid  bool `json:"valid"`
			Errors []struct {
				Field   string `json:"field"`
				Rule    string `json:"rule"`
				Message string `json:"message"`
			} `json:"errors"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.False(t, body.Success)
	assert.False(t, body.Data.Valid)
	require.Len(t, body.Data.Errors, 1)
	assert.Equal(t, "lifecycle.install", body.Data.Errors[0].Field)
	assert.Equal(t, "missing_pair", body.Data.Errors[0].Rule)
}

func TestValidate_ServiceError_Returns500(t *testing.T) {
	svc := &mocks.ArrowService{ValidateManifestErr: errors.New("translator failed")}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest/validate", bytes.NewBufferString("not yaml"))
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSeed_ReadBodyError_Returns400(t *testing.T) {
	_, r := setup(&mocks.ArrowService{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest", &errorReader{})
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestValidate_ReadBodyError_Returns400(t *testing.T) {
	_, r := setup(&mocks.ArrowService{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/manifest/validate", &errorReader{})
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// errorReader is an io.Reader that always returns an error.
type errorReader struct{}

func (e *errorReader) Read(_ []byte) (int, error) {
	return 0, errors.New("simulated read error")
}

func assertSuccess(t *testing.T, body []byte) {
	t.Helper()
	var env struct {
		Success bool `json:"success"`
	}
	require.NoError(t, json.Unmarshal(body, &env))
	assert.True(t, env.Success)
}

// POST and PATCH take no body: the selector lives in the path and an update
// always advances to what is available. Whatever a client sends is ignored.
func TestAddAndUpdate_IgnoreAnyBody(t *testing.T) {
	testCases := []struct {
		name   string
		method string
		want   int
		calls  func(*mocks.ArrowService) []domain.Namespace
	}{
		{"add", http.MethodPost, http.StatusCreated, func(s *mocks.ArrowService) []domain.Namespace { return s.AddCalls }},
		{"update", http.MethodPatch, http.StatusOK, func(s *mocks.ArrowService) []domain.Namespace { return s.UpdateCalls }},
	}
	bodies := []string{"", `{"channel":"beta","ref":"v9","upgrade_ref":"v10"}`, `not json at all`}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var responses []string
			for _, body := range bodies {
				svc := &mocks.ArrowService{}
				_, r := setup(svc)
				w := httptest.NewRecorder()
				req := httptest.NewRequest(tc.method, encodedNS+"@stable", bytes.NewBufferString(body))
				req.Header.Set("Content-Type", "application/json")
				r.ServeHTTP(w, req)

				assert.Equal(t, tc.want, w.Code)
				assert.Equal(t, []domain.Namespace{"github.com/user/repo@stable"}, tc.calls(svc))
				responses = append(responses, w.Body.String())
			}
			for _, got := range responses[1:] {
				assert.JSONEq(t, responses[0], got)
			}
		})
	}
}

func TestAddAndUpdate_InvalidNamespace_Returns400(t *testing.T) {
	badPaths := []struct {
		name string
		path string
	}{
		{"single segment", "/v0/arrow/notanamespace"},
		{"two segments", "/v0/arrow/github.com%2Fuser"},
		{"five segments", "/v0/arrow/github.com%2Fa%2Fb%2Fc%2Fd"},
		{"empty segment", "/v0/arrow/github.com%2F%2Frepo"},
		{"empty segment with ref", "/v0/arrow/github.com%2Fuser%2F@v1"},
	}
	methods := []string{http.MethodPost, http.MethodPatch}

	for _, method := range methods {
		for _, tc := range badPaths {
			t.Run(method+" "+tc.name, func(t *testing.T) {
				svc := &mocks.ArrowService{}
				_, r := setup(svc)
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(method, tc.path, nil))

				assert.Equal(t, http.StatusBadRequest, w.Code)
				assert.Empty(t, svc.AddCalls)
				assert.Empty(t, svc.UpdateCalls)

				var env struct {
					Success bool `json:"success"`
				}
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
				assert.False(t, env.Success)
			})
		}
	}
}

// The update reports what it found: an installed row keeps its version and
// only names the available ref, which the runtime update then moves it to.
func TestUpdate_ReturnsTheResult(t *testing.T) {
	svc := &mocks.ArrowService{UpdateResult: models.UpdateResult{
		Available: &domain.Available{Ref: "v1.1.0", Commit: "c2"},
	}}
	_, r := setup(svc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, encodedNS+"@stable", nil))

	require.Equal(t, http.StatusOK, w.Code)
	var env struct {
		Success   bool   `json:"success"`
		Namespace string `json:"namespace"`
		Data      struct {
			AddedDeps []string `json:"added_deps"`
			Available *struct {
				Ref    string `json:"ref"`
				Commit string `json:"commit"`
			} `json:"available"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.True(t, env.Success)
	assert.Equal(t, "github.com/user/repo@stable", env.Namespace)
	assert.NotNil(t, env.Data.AddedDeps)
	require.NotNil(t, env.Data.Available)
	assert.Equal(t, "v1.1.0", env.Data.Available.Ref)
	assert.Equal(t, "c2", env.Data.Available.Commit)
}

func answering(
	err error,
) func(context.Context, domain.Namespace) (diskusage.Usage, error) {
	return func(context.Context, domain.Namespace) (diskusage.Usage, error) {
		return diskusage.Usage{Bytes: 412345678, Files: 1204, MeasuredAt: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)}, err
	}
}

func TestMeasureUsage(
	t *testing.T,
) {
	testCases := []struct {
		name string
		path string
		err  error
		want int
		body string
	}{
		{
			name: "measured", path: encodedNS + "/usage", want: http.StatusOK,
			body: `{"success":true,"error":null,"data":{"bytes":412345678,"files":1204,"measured_at":"2026-12-23T14:05:00Z"}}`,
		},
		{
			name: "nothing is installed", path: encodedNS + "/usage", err: apperrors.ErrStateViolation, want: http.StatusUnprocessableEntity,
			body: `{"success":false,"error":"state violation","code":"state_violation","namespace":"github.com/user/repo"}`,
		},
		{
			name: "not a namespace", path: "/v0/arrow/nowhere/usage", want: http.StatusBadRequest,
			body: `{"success":false,"error":"invalid namespace","code":"invalid_namespace","namespace":"nowhere"}`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, r := setup(&mocks.ArrowService{MeasureUsageFn: answering(tc.err)})
			w := httptest.NewRecorder()

			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))

			assert.Equal(t, tc.want, w.Code)
			assert.JSONEq(t, tc.body, w.Body.String())
		})
	}
}

func TestMeasureUsage_AClientThatLeftGetsNoAnswer(
	t *testing.T,
) {
	ctx, leave := context.WithCancel(context.Background())
	_, r := setup(&mocks.ArrowService{MeasureUsageFn: func(asked context.Context, _ domain.Namespace) (diskusage.Usage, error) {
		leave()
		<-asked.Done()
		return diskusage.Usage{}, asked.Err()
	}})
	w := httptest.NewRecorder()

	r.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, encodedNS+"/usage", nil))

	assert.Empty(t, w.Body.String())
}

func TestReading_ANameThatCanBeNoNamespace_IsRefusedAsOne(
	t *testing.T,
) {
	names := []string{"nonsense", "a%2Fb", "nonsense@stable", "github.com%2F%2Frepo"}
	for _, part := range []string{"", "/manifest", "/readme", "/dependencies", "/channels"} {
		t.Run("arrow"+part, func(
			t *testing.T,
		) {
			assert.Equal(t, []int{400, 400, 400, 400}, refusalsOf(t, names, part))
		})
	}
}

func refusalsOf(
	t *testing.T,
	names []string,
	part string,
) (statuses []int) {
	t.Helper()
	_, r := setup(nil)
	for _, name := range names {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/arrow/"+name+part, nil))
		assert.Contains(t, w.Body.String(), apperrors.CodeInvalidNamespace)
		statuses = append(statuses, w.Code)
	}
	return statuses
}

func TestSwitch(
	t *testing.T,
) {
	const path = encodedNS + "@stable/switch"
	testCases := []struct {
		name       string
		path       string
		body       string
		installing bool
		err        error
		want       int
		answer     string
	}{
		{
			name: "the install began", path: path, body: `{"selector":" nightly ","variables":{"PORT":"8080"}}`, installing: true,
			want: http.StatusAccepted, answer: `{"success":true,"error":null,"namespace":"github.com/user/repo@nightly"}`,
		},
		{
			name: "nothing was installed", path: path, body: `{"selector":"nightly","variables":{"PORT":"8080"}}`,
			want: http.StatusOK, answer: `{"success":true,"error":null,"namespace":"github.com/user/repo@nightly"}`,
		},
		{
			name: "the new name is taken", path: path, body: `{"selector":"nightly","variables":{"PORT":"8080"}}`, err: apperrors.ErrAlreadyExists,
			want:   http.StatusConflict,
			answer: `{"success":false,"namespace":"github.com/user/repo@nightly","code":"already_exists","error":"already exists"}`,
		},
		{name: "no namespace", path: "/v0/arrow/nonsense/switch", body: `{"selector":"nightly"}`, want: http.StatusBadRequest},
		{name: "no JSON", path: path, body: "nightly", want: http.StatusBadRequest},
		{name: "no selector", path: path, body: `{"selector":"  "}`, want: http.StatusBadRequest},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, r := setup(&mocks.ArrowService{SwitchFn: func(
				_ context.Context,
				ns domain.Namespace,
				selector string,
				vars map[string]string,
			) (domain.Namespace, bool, error) {
				assert.Equal(t, map[string]string{"PORT": "8080"}, vars)
				return ns.WithRef(selector), tc.installing, tc.err
			}})
			w := httptest.NewRecorder()

			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body)))

			assert.Equal(t, tc.want, w.Code)
			if tc.answer != "" {
				assert.JSONEq(t, tc.answer, w.Body.String())
			}
		})
	}
}
