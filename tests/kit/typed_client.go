//go:build integration

package kit

import (
	"encoding/json"
	"io"
	"net/url"
	"testing"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
)

// apiEnvelope mirrors the JSON wrapper used by all API responses.
type apiEnvelope[T any] struct {
	Success bool    `json:"success"`
	Error   *string `json:"error"`
	Data    T       `json:"data,omitempty"`
}

// TypedClient wraps Client and decodes responses into dto.* structs.
// Use this in happy-path tests. Use Client directly only for error-path tests
// that need to inspect raw status codes without a valid body to decode.
type TypedClient struct {
	raw *Client
	t   *testing.T
}

// NewTypedClient creates a TypedClient pointed at baseURL, routing through socketPath.
func NewTypedClient(t *testing.T, baseURL, socketPath string) *TypedClient {
	t.Helper()
	return &TypedClient{raw: NewClient(t, baseURL, socketPath), t: t}
}

// Add adds the arrow and returns the HTTP status code.
func (tc *TypedClient) Add(ns string) int {
	resp := tc.raw.Add(ns)
	defer resp.Body.Close()
	return resp.StatusCode
}

// Remove removes the arrow and returns the HTTP status code.
func (tc *TypedClient) Remove(ns string) int {
	resp := tc.raw.Remove(ns)
	defer resp.Body.Close()
	return resp.StatusCode
}

// List returns all catalog entries and the HTTP status code.
func (tc *TypedClient) List() ([]dto.ArrowListItemDTO, int) {
	resp := tc.raw.List()
	defer resp.Body.Close()
	var env apiEnvelope[[]dto.ArrowListItemDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.List: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// ListUserInstalled returns the user-installed catalog entries, what the
// desktop library shows, and the HTTP status code.
func (tc *TypedClient) ListUserInstalled() ([]dto.ArrowListItemDTO, int) {
	resp := tc.raw.ListUserInstalled()
	defer resp.Body.Close()
	var env apiEnvelope[[]dto.ArrowListItemDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.ListUserInstalled: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// GetDetail returns the arrow detail and the HTTP status code.
func (tc *TypedClient) GetDetail(ns string) (dto.ArrowDetailDTO, int) {
	resp := tc.raw.GetDetail(ns)
	defer resp.Body.Close()
	var env apiEnvelope[dto.ArrowDetailDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.GetDetail: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

func (tc *TypedClient) Runtime(
	ns string,
) (dto.ArrowRuntimeDTO, int) {
	return get[dto.ArrowRuntimeDTO](tc, "/v0/runtime/"+url.PathEscape(ns))
}

func (tc *TypedClient) Output(
	ns string,
	method string,
) (outputdto.DTO, int) {
	return get[outputdto.DTO](tc, "/v0/runtime/"+url.PathEscape(ns)+"/output?method="+url.QueryEscape(method))
}

func get[T any](
	tc *TypedClient,
	path string,
) (T, int) {
	tc.t.Helper()
	resp := tc.raw.Get(path)
	defer resp.Body.Close()
	var env apiEnvelope[T]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient: get %s: decode: %v", path, err)
	}
	return env.Data, resp.StatusCode
}

// GetManifest returns the arrow manifest and the HTTP status code.
func (tc *TypedClient) GetManifest(ns string) (dto.ArrowManifestDTO, int) {
	resp := tc.raw.GetManifest(ns)
	defer resp.Body.Close()
	var env apiEnvelope[dto.ArrowManifestDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.GetManifest: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// GetSub returns the status code and raw body of one of an arrow's detail
// sub-resources.
func (tc *TypedClient) GetSub(ns, sub string) (int, []byte) {
	resp := tc.raw.GetSub(ns, sub)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		tc.t.Fatalf("TypedClient.GetSub %s: read: %v", sub, err)
	}
	return resp.StatusCode, body
}

// Update patches the arrow manifest and returns the HTTP status code.
func (tc *TypedClient) Update(ns string, body map[string]any) int {
	resp := tc.raw.Update(ns, body)
	defer resp.Body.Close()
	return resp.StatusCode
}

// CheckAvailable sends PATCH /v0/arrow/:ns, which re-resolves what is ahead
// of the row, and returns what it reported and the HTTP status code.
func (tc *TypedClient) CheckAvailable(ns string) (dto.UpdateResultDTO, int) {
	resp := tc.raw.Update(ns, map[string]any{})
	defer resp.Body.Close()
	var env apiEnvelope[dto.UpdateResultDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.CheckAvailable: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// Channels returns the channels ns's repository publishes and the HTTP
// status code.
func (tc *TypedClient) Channels(ns string) (dto.ChannelListDTO, int) {
	resp := tc.raw.Channels(ns)
	defer resp.Body.Close()
	var env apiEnvelope[dto.ChannelListDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.Channels: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// Execute triggers a lifecycle method and returns the HTTP status code.
func (tc *TypedClient) Execute(ns, method string, vars map[string]string) int {
	resp := tc.raw.Execute(ns, method, vars)
	defer resp.Body.Close()
	return resp.StatusCode
}

// Install triggers the install lifecycle and returns the HTTP status code.
func (tc *TypedClient) Install(ns string, vars map[string]string) int {
	return tc.Execute(ns, "install", vars)
}

// Uninstall triggers the uninstall lifecycle and returns the HTTP status code.
func (tc *TypedClient) Uninstall(ns string, vars map[string]string) int {
	return tc.Execute(ns, "uninstall", vars)
}

// Stop triggers the stop lifecycle and returns the HTTP status code.
func (tc *TypedClient) Stop(ns string) int {
	return tc.Execute(ns, "stop", nil)
}

// Seed seeds the arrow from a raw manifest body and returns the HTTP status code.
func (tc *TypedClient) Seed(ns string, body []byte) int {
	resp := tc.raw.Seed(ns, body)
	defer resp.Body.Close()
	return resp.StatusCode
}

// Adopt declares ns already installed at resolvedRef and returns the HTTP
// status code.
func (tc *TypedClient) Adopt(ns, resolvedRef string) int {
	resp := tc.raw.Adopt(ns, resolvedRef)
	defer resp.Body.Close()
	return resp.StatusCode
}

// Validate validates a manifest body and returns the validation result and HTTP status code.
func (tc *TypedClient) Validate(ns string, body []byte) (dto.ValidationResultDTO, int) {
	resp := tc.raw.Validate(ns, body)
	defer resp.Body.Close()
	var env apiEnvelope[dto.ValidationResultDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.Validate: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// CollectionFollow follows a quiver and returns the HTTP status code.
func (tc *TypedClient) CollectionFollow(ns string) int {
	resp := tc.raw.CollectionFollow(ns)
	defer resp.Body.Close()
	return resp.StatusCode
}

// CollectionUnfollow unfollows a quiver and returns the HTTP status code.
func (tc *TypedClient) CollectionUnfollow(ns string) int {
	resp := tc.raw.CollectionUnfollow(ns)
	defer resp.Body.Close()
	return resp.StatusCode
}

// CollectionGet returns the quiver detail and the HTTP status code.
func (tc *TypedClient) CollectionGet(ns string) (dto.CollectionDetailDTO, int) {
	resp := tc.raw.CollectionGet(ns)
	defer resp.Body.Close()
	var env apiEnvelope[dto.CollectionDetailDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.CollectionGet: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// CollectionList returns the quiver list and the HTTP status code.
func (tc *TypedClient) CollectionList(followed *bool) ([]dto.CollectionListItemDTO, int) {
	resp := tc.raw.CollectionList(followed)
	defer resp.Body.Close()
	var env apiEnvelope[[]dto.CollectionListItemDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.CollectionList: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// CollectionSeedManifest seeds a quiver from a raw manifest body and returns the HTTP status code.
func (tc *TypedClient) CollectionSeedManifest(ns string, body []byte) int {
	resp := tc.raw.CollectionSeedManifest(ns, body)
	defer resp.Body.Close()
	return resp.StatusCode
}

// CollectionValidateManifest validates a quiver manifest and returns the result and HTTP status code.
func (tc *TypedClient) CollectionValidateManifest(ns string, body []byte) (dto.ValidationResultDTO, int) {
	resp := tc.raw.CollectionValidateManifest(ns, body)
	defer resp.Body.Close()
	var env apiEnvelope[dto.ValidationResultDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.CollectionValidateManifest: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// Search returns the ranked local results and the HTTP status code.
func (tc *TypedClient) Search(query string, params SearchParams) ([]dto.SearchResultDTO, int) {
	resp := tc.raw.Search(query, params)
	defer resp.Body.Close()
	var env apiEnvelope[[]dto.SearchResultDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.Search: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// Discover starts a discovery pass for query and returns the started job and
// the HTTP status code.
func (tc *TypedClient) Discover(query string) (dto.DiscoveryJobStartedDTO, int) {
	body, err := json.Marshal(dto.DiscoverRequestDTO{Q: query})
	if err != nil {
		tc.t.Fatalf("TypedClient.Discover: marshal body: %v", err)
	}
	resp := tc.raw.Discover(string(body))
	defer resp.Body.Close()
	var env apiEnvelope[dto.DiscoveryJobStartedDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.Discover: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// Home returns the home shelves and the HTTP status code.
func (tc *TypedClient) Home() (dto.HomeDTO, int) {
	resp := tc.raw.Home()
	defer resp.Body.Close()
	var env apiEnvelope[dto.HomeDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.Home: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// RefreshHome asks for the home shelves to be rebuilt and returns the HTTP
// status code and the response body, which is empty on success.
func (tc *TypedClient) RefreshHome() (int, []byte) {
	resp := tc.raw.RefreshHome()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		tc.t.Fatalf("TypedClient.RefreshHome: read body: %v", err)
	}
	return resp.StatusCode, body
}

// DiscoveryJob returns the job summary and the HTTP status code.
func (tc *TypedClient) DiscoveryJob(jobID string) (dto.DiscoveryJobDTO, int) {
	resp := tc.raw.DiscoveryJob(jobID)
	defer resp.Body.Close()
	var env apiEnvelope[dto.DiscoveryJobDTO]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		tc.t.Fatalf("TypedClient.DiscoveryJob: decode: %v", err)
	}
	return env.Data, resp.StatusCode
}

// collectionManifestResponse mirrors domain.Collection JSON (no envelope, capital keys, no JSON tags).
type collectionManifestResponse struct {
	Meta   collectionMetaResponse    `json:"Meta"`
	Arrows []collectionArrowResponse `json:"Arrows"`
}

type collectionMetaResponse struct {
	Name        string   `json:"Name"`
	Description string   `json:"Description"`
	URL         string   `json:"URL"`
	Maintainers []string `json:"Maintainers"`
	Tags        []string `json:"Tags"`
}

type collectionArrowResponse struct {
	Namespace string `json:"Namespace"`
}

// CollectionGetManifest fetches the raw cached quiver manifest and returns a decoded response and status code.
func (tc *TypedClient) CollectionGetManifest(ns string) (collectionManifestResponse, int) {
	resp := tc.raw.CollectionGetManifest(ns)
	defer resp.Body.Close()
	var m collectionManifestResponse
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		tc.t.Fatalf("TypedClient.CollectionGetManifest: decode: %v", err)
	}
	return m, resp.StatusCode
}
