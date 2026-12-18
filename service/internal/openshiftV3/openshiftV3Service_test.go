package openshiftV3

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	testNamespace      = "test-namespace"
	testDeploymentName = "testDeploymentName"
	testRoute          = "testRoute"
)

const testKubeConfig = `apiVersion: v1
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

func TestGetKubeConfig_Local(t *testing.T) {
	r := require.New(t)

	kubeconfigFile := filepath.Join(t.TempDir(), "kubeconfig")
	r.NoError(os.WriteFile(kubeconfigFile, []byte(testKubeConfig), 0o600))
	t.Setenv("KUBECONFIG", kubeconfigFile)

	config, err := GetKubeConfig(true)
	r.NoError(err)
	r.Equal("https://127.0.0.1:6443", config.Host)
	r.Equal(float32(50), config.QPS)
	r.Equal(100, config.Burst)
}

func TestGetKubeConfig_InCluster_NotAvailable(t *testing.T) {
	r := require.New(t)
	// force the in-cluster lookup to fail even if the tests run inside a cluster
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")

	_, err := GetKubeConfig(false)
	r.Error(err)
}
