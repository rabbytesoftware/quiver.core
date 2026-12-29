//go:build integration

package deps_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/method"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	patience = 120 * time.Second

	shopManifest = `schema: "arrow@v0"
metadata:
  name: quiver-test.shop
  description: Arrow with a port of its own that needs service-b
netbridge:
  - name: SHOP_PORT
    protocol: tcp
    default: 9100
targets:
  "*":
    services:
      - quiver.test/quiver-test/service-b@v1
    lifecycle:
      install:
        - type: run
          command: echo installed
          title: Install
          timeout: 10s
      execute:
        - type: run
          command: sleep 3600
          title: Execute
          timeout: 3700s
      stop:
        - type: signal
          signal: graceful
          timeout: 10s
      uninstall:
        - type: run
          command: echo uninstalled
          title: Uninstall
          timeout: 10s
`
)

type exposed struct {
	owner string
	names []string
}

func waitExposed(
	reports <-chan exposed,
	owner string,
	names ...string,
) {
	for report := range reports {
		if report.owner == owner && slices.Equal(report.names, names) {
			return
		}
	}
}

func (s *DepsSuite) shopWithPorts() (*kit.Env, *kit.TypedClient, <-chan exposed) {
	reports := make(chan exposed, 256)
	env, tc := s.shop(kit.WithNetbridge(&mocks.Netbridge{
		OnExpose: func(owner string, names []string) { reports <- exposed{owner: owner, names: names} },
	}))
	return env, tc, reports
}

func (s *DepsSuite) shop(
	opts ...kit.EnvOption,
) (*kit.Env, *kit.TypedClient) {
	env := s.NewEnv(opts...)
	tc := env.TypedClient(s.T())
	shop := kit.NSFor("quiver-test/shop", "v1")
	s.Equal(http.StatusCreated, tc.Seed(shop, []byte(shopManifest)))
	s.Equal(http.StatusAccepted, tc.Install(shop, nil))
	env.WaitForState(s.T(), kit.NSFor("quiver-test/service-b", "v1"), domain.ArrowStateReady, patience)
	env.WaitForState(s.T(), shop, domain.ArrowStateReady, patience)
	return env, tc
}

func (s *DepsSuite) TestServices_RunWithTheirArrowAndOpenTheirPorts() {
	env, tc, reports := s.shopWithPorts()
	shop, service := kit.NSFor("quiver-test/shop", "v1"), kit.NSFor("quiver-test/service-b", "v1")
	s.NotContains(env.StateHistory(service), string(domain.ArrowStateRunning))

	detail, status := tc.GetDetail(shop)
	s.Equal(http.StatusOK, status)
	asked := method.ConsentDTO{Permissions: []method.ConsentPermissionDTO{}}
	s.Equal([]method.DTO{
		{Name: "install", Kind: "lifecycle", Consent: asked},
		{Name: "update", Kind: "lifecycle", Consent: asked},
		{Name: "execute", Kind: "lifecycle", Consent: method.ConsentDTO{Required: true, Permissions: []method.ConsentPermissionDTO{
			{Type: "internet", Arrow: shop, Ports: []string{"SHOP_PORT"}},
			{Type: "internet", Arrow: service, Ports: []string{"TEST_PORT"}},
		}}},
		{Name: "stop", Kind: "lifecycle", Consent: asked},
		{Name: "uninstall", Kind: "lifecycle", Consent: asked},
	}, detail.Methods)

	s.Equal(http.StatusAccepted, tc.Execute(shop, domain.MethodExecute, nil))
	env.WaitForState(s.T(), service, domain.ArrowStateRunning, patience)
	env.WaitForState(s.T(), shop, domain.ArrowStateRunning, patience)
	waitExposed(reports, service, "TEST_PORT")
	waitExposed(reports, shop, "SHOP_PORT")

	s.Equal(http.StatusAccepted, tc.Stop(shop))
	env.WaitForState(s.T(), shop, domain.ArrowStateReady, patience)
	env.WaitForState(s.T(), service, domain.ArrowStateReady, patience)
	waitExposed(reports, service)
}

func (s *DepsSuite) TestServices_StartedByThePersonStays() {
	env, tc, _ := s.shopWithPorts()
	shop, service := kit.NSFor("quiver-test/shop", "v1"), kit.NSFor("quiver-test/service-b", "v1")

	s.Equal(http.StatusAccepted, tc.Execute(service, domain.MethodExecute, nil))
	env.WaitForState(s.T(), service, domain.ArrowStateRunning, patience)
	s.Equal(http.StatusAccepted, tc.Execute(shop, domain.MethodExecute, nil))
	env.WaitForState(s.T(), shop, domain.ArrowStateRunning, patience)
	s.Equal(http.StatusAccepted, tc.Stop(shop))
	env.WaitForState(s.T(), shop, domain.ArrowStateReady, patience)

	s.Equal(http.StatusAccepted, tc.Stop(service))
	env.WaitForState(s.T(), service, domain.ArrowStateReady, patience)
	s.Equal([]string{"installing", "ready", "running", "stopping", "ready"}, slices.Compact(env.StateHistory(service)))
}

func (s *DepsSuite) TestServices_StopAndStartAtOnceEndsWithBothRunning() {
	env, tc, _ := s.shopWithPorts()
	shop, service := kit.NSFor("quiver-test/shop", "v1"), kit.NSFor("quiver-test/service-b", "v1")
	s.Equal(http.StatusAccepted, tc.Execute(shop, domain.MethodExecute, nil))
	env.WaitForState(s.T(), shop, domain.ArrowStateRunning, patience)

	s.Equal(http.StatusAccepted, tc.Stop(shop))
	env.WaitForState(s.T(), shop, domain.ArrowStateReady, patience)
	s.Equal(http.StatusAccepted, tc.Execute(shop, domain.MethodExecute, nil))

	env.WaitForState(s.T(), shop, domain.ArrowStateRunning, patience)
	env.WaitForState(s.T(), service, domain.ArrowStateRunning, patience)
}

func (s *DepsSuite) TestPorts_ANumberInUseRefusesTheRunBeforeItsServicesStart() {
	env, tc := s.shop()
	shop, service := kit.NSFor("quiver-test/shop", "v1"), kit.NSFor("quiver-test/service-b", "v1")
	other, err := net.Listen("tcp4", "0.0.0.0:0")
	s.Require().NoError(err)
	port := other.Addr().(*net.TCPAddr).Port
	chosen := map[string]string{"SHOP_PORT": strconv.Itoa(port)}

	resp := env.Client(s.T()).Execute(shop, domain.MethodExecute, chosen)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	s.Require().NoError(err)
	s.Equal(http.StatusUnprocessableEntity, resp.StatusCode)
	s.JSONEq(fmt.Sprintf(
		`{"success": false, "error": "port %d is already in use", "code": "port_taken", "namespace": %q, "detail": {"name": "SHOP_PORT", "port": %d}}`,
		port, shop, port,
	), string(body))
	s.NotContains(env.StateHistory(service), string(domain.ArrowStateRunning))
	s.NotContains(env.StateHistory(shop), string(domain.ArrowStateRunning))

	s.Require().NoError(other.Close())
	s.Equal(http.StatusAccepted, tc.Execute(shop, domain.MethodExecute, chosen))
	env.WaitForState(s.T(), shop, domain.ArrowStateRunning, patience)
	detail, status := tc.GetDetail(shop)
	s.Equal(http.StatusOK, status)
	s.Equal(chosen["SHOP_PORT"], detail.ActiveRun.Variables["SHOP_PORT"])
}
