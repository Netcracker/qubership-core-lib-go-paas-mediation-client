package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bgStateMonitor "github.com/netcracker/qubership-core-lib-go-bg-state-monitor/v2"
	"github.com/netcracker/qubership-core-lib-go-paas-mediation-client/v8/types"
	"github.com/netcracker/qubership-core-lib-go/v3/security"
	"github.com/netcracker/qubership-core-lib-go/v3/serviceloader"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/rest"
)

const testKubeConfigForInit = `apiVersion: v1
clusters:
- cluster:
    server: https://127.0.0.1:6443
  name: test-cluster
contexts:
- context:
    cluster: test-cluster
    user: test-user
  name: test-context
current-context: test-context
kind: Config
preferences: {}
users:
- name: test-user
  user:
    token: test-token
`

func TestInitLocalClient(t *testing.T) {
	r := require.New(t)

	fakeHome := t.TempDir()
	kubeconfigFile := filepath.Join(fakeHome, ".kube", "config")
	r.NoError(os.MkdirAll(filepath.Dir(kubeconfigFile), 0o755))
	r.NoError(os.WriteFile(kubeconfigFile, []byte(testKubeConfigForInit), 0o600))
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("KUBECONFIG", kubeconfigFile)
	prepareEnv("kubernetes")
	defer cleanUpEnv()

	api, err := initLocalClient()
	r.NoError(err)
	r.NotNil(api)
	r.NotNil(api.KubernetesInterface)
	r.NotNil(api.CertmanagerInterface)
	r.NotNil(api.GatewayInterface)
	r.NotNil(api.DynamicInterface)

	// Assert the client-side rate limits (QPS=50, Burst=100) are applied to the created client.
	rateLimiter := api.CoreV1().RESTClient().GetRateLimiter()
	r.NotNil(rateLimiter)
	// With Burst=100 nearly the first 100 immediate TryAccept calls succeed, while with the
	// client-go defaults (QPS=5, Burst=10) only ~10 would, so the check fails if the
	// rate limits are not applied on the init path.
	accepted := 0
	for i := 0; i < 150; i++ {
		if rateLimiter.TryAccept() {
			accepted++
		}
	}
	r.Greater(accepted, 50)
}

func TestInitInClusterClient_NotAvailable(t *testing.T) {
	r := require.New(t)
	// force the in-cluster lookup to fail even if the tests run inside a cluster
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	prepareEnv("kubernetes")
	defer cleanUpEnv()

	_, err := initInClusterClient()
	r.Error(err)
}

func TestWithK8sClientRateLimits(t *testing.T) {
	r := require.New(t)

	config, err := WithK8sClientRateLimits(&rest.Config{}, nil)
	r.NoError(err)
	r.Equal(float32(50), config.QPS)
	r.Equal(100, config.Burst)

	expectedErr := errors.New("test error")
	config, err = WithK8sClientRateLimits(nil, expectedErr)
	r.Nil(config)
	r.ErrorIs(err, expectedErr)
}

func init() {
	serviceloader.Register(1, &security.DummyToken{})
}

func TestCreatePlatformService_Consul(t *testing.T) {
	assertions := require.New(t)

	ctx, cancel := context.WithCancel(context.Background())
	ts := createTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, fmt.Sprintf("/v1/kv/"+bgStateMonitor.BgStateConsulPathNew, testNamespace)) &&
			r.URL.Query().Get("index") == "" {
			w.Header().Add("X-Consul-Index", "1")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(nil)
		} else if r.Method == "GET" && strings.HasPrefix(r.URL.Path, fmt.Sprintf("/v1/kv/"+bgStateMonitor.BgStateConsulPath, testNamespace)) &&
			r.URL.Query().Get("index") == "" {
			w.Header().Add("X-Consul-Index", "1")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(nil)
		} else if r.Method == "GET" && strings.HasPrefix(r.URL.Path, fmt.Sprintf("/v1/kv/"+bgStateMonitor.BgStateConsulPath, testNamespace)) &&
			r.URL.Query().Get("index") == "1" {
			// wait to imitate long polling request
			select {
			case <-ctx.Done():
				w.Header().Add("X-Consul-Index", "2")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write(nil)
			}
		} else {
			panic("unexpected consul request, method: " + r.Method + ", url: " + r.URL.Path)
		}
	})
	defer ts.Close()

	builder := NewPlatformClientBuilder().
		WithPlatformType(types.Kubernetes).
		WithClients(prepareFakeClients()).
		WithNamespace(testNamespace).
		WithConsul(true, ts.URL, "test-token")

	client, err := createPlatformService(builder)
	assertions.Nil(err)
	assertions.NotNil(client)
	cancel()
}

func TestCreatePlatformService_Consul_Enabled(t *testing.T) {
	assertions := require.New(t)
	attempts := 3
	ctx, cancel := context.WithCancel(context.Background())
	ts := createTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, fmt.Sprintf("/v1/kv/"+bgStateMonitor.BgStateConsulPathNew, testNamespace)) &&
			r.URL.Query().Get("index") == "" {
			w.Header().Add("X-Consul-Index", "1")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(nil)
		} else if r.Method == "GET" && strings.HasPrefix(r.URL.Path, fmt.Sprintf("/v1/kv/"+bgStateMonitor.BgStateConsulPath, testNamespace)) &&
			r.URL.Query().Get("index") == "" {
			w.Header().Add("X-Consul-Index", "1")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(nil)
		} else if r.Method == "GET" && strings.HasPrefix(r.URL.Path, fmt.Sprintf("/v1/kv/"+bgStateMonitor.BgStateConsulPath, testNamespace)) &&
			r.URL.Query().Get("index") == "1" {
			// wait to imitate long polling request
			select {
			case <-ctx.Done():
				w.Header().Add("X-Consul-Index", "1")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write(nil)
			}
		} else {
			panic("unexpected consul request, method: " + r.Method + ", url: " + r.URL.Path)
		}
	})
	defer ts.Close()

	consulRetryDuration = time.Millisecond
	consulRetries = attempts - 1

	builder := NewPlatformClientBuilder().
		WithPlatformType(types.Kubernetes).
		WithClients(prepareFakeClients()).
		WithNamespace(testNamespace).
		WithConsul(true, ts.URL)

	client, err := createPlatformService(builder)
	assertions.NoError(err)
	assertions.NotNil(client)

	cancel()
}

func createTestServer(fn func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(fn))
}

func TestCreatePlatformService_WithGatewaySystemFromBuilder_k8s(t *testing.T) {
	r := require.New(t)
	prepareEnv("kubernetes")
	defer cleanUpEnv()

	builder := NewPlatformClientBuilder().
		WithPlatformType(types.Kubernetes).
		WithClients(prepareFakeClients()).
		WithNamespace(testNamespace).
		WithWatchExecutor(getTestWatchExecutor(t)).
		WithGatewaySystemType("gateway-api-default").
		WithGatewaySystemNamespace("builder-ns").
		WithGatewaySystemName("builder-gateway")

	client, err := createPlatformService(builder)
	r.NoError(err)
	kube := getK8sEntityFromClient(client)
	r.Equal("gateway-api-default", kube.GatewaySystem.Type)
	r.Equal("builder-ns", kube.GatewaySystem.Namespace)
	r.Equal("builder-gateway", kube.GatewaySystem.Name)
}

func TestCreatePlatformService_GatewaySystemDefaultsWithoutConfig_k8s(t *testing.T) {
	r := require.New(t)
	prepareEnv("kubernetes")
	defer cleanUpEnv()

	builder := NewPlatformClientBuilder().
		WithPlatformType(types.Kubernetes).
		WithClients(prepareFakeClients()).
		WithNamespace(testNamespace).
		WithWatchExecutor(getTestWatchExecutor(t))

	client, err := createPlatformService(builder)
	r.NoError(err)
	kube := getK8sEntityFromClient(client)
	r.Empty(kube.GatewaySystem.Type)
	r.Equal("gateway-system", kube.GatewaySystem.Namespace)
	r.Equal("default-external-gateway", kube.GatewaySystem.Name)
}
