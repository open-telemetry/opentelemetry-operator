// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package cluster

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	cgtesting "k8s.io/client-go/testing"
)

func TestPluralFor(t *testing.T) {
	tests := []struct {
		kind string
		want string
	}{
		// regular plurals
		{"Deployment", "deployments"},
		{"Pod", "pods"},
		{"Service", "services"},
		{"ConfigMap", "configmaps"},
		// irregular — naive "+es" heuristic gets these wrong
		{"Ingress", "ingresses"},
		{"NetworkPolicy", "networkpolicies"},
		// opentelemetry.io kinds
		{"OpenTelemetryCollector", "opentelemetrycollectors"},
		{"OpAMPBridge", "opampbridges"},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			assert.Equal(t, tt.want, pluralFor(tt.kind))
		})
	}
}

func TestResourceDirNamespaced(t *testing.T) {
	collectionDir := t.TempDir()
	got := resourceDir(collectionDir, "test-ns", "opentelemetry.io", "opentelemetrycollectors")
	want := filepath.Join(collectionDir, "namespaces", "test-ns", "opentelemetry.io", "opentelemetrycollectors")
	assert.Equal(t, want, got)
}

func TestResourceDirCoreGroup(t *testing.T) {
	collectionDir := t.TempDir()
	// Empty API group (core resources like Service, ConfigMap) must map to "core" in the path.
	got := resourceDir(collectionDir, "test-ns", "", "services")
	want := filepath.Join(collectionDir, "namespaces", "test-ns", "core", "services")
	assert.Equal(t, want, got)
}

func TestResourceDirClusterScoped(t *testing.T) {
	collectionDir := t.TempDir()
	got := resourceDir(collectionDir, "", "apiextensions.k8s.io", "customresourcedefinitions")
	want := filepath.Join(collectionDir, "cluster-scoped-resources", "apiextensions.k8s.io", "customresourcedefinitions")
	assert.Equal(t, want, got)
}

func TestWriteToFileNaming(t *testing.T) {
	collectionDir := t.TempDir()
	scheme := buildTestScheme()

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-deployment",
			Namespace: "test-ns",
		},
	}

	writeToFile(collectionDir, deployment, scheme)

	// New naming: <name>.yaml, not <kind>-<name>.yaml
	expectedPath := filepath.Join(collectionDir, "namespaces", "test-ns", "apps", "deployments", "my-deployment.yaml")
	assert.FileExists(t, expectedPath)

	wrongPath := filepath.Join(collectionDir, "namespaces", "test-ns", "apps", "deployments", "deployment-my-deployment.yaml")
	assert.NoFileExists(t, wrongPath)
}

func TestWriteToFileGVK(t *testing.T) {
	collectionDir := t.TempDir()
	scheme := buildTestScheme()

	// Simulate controller-runtime List behavior: TypeMeta is not set on items.
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-deployment",
			Namespace: "test-ns",
		},
	}

	writeToFile(collectionDir, deployment, scheme)

	yamlPath := filepath.Join(collectionDir, "namespaces", "test-ns", "apps", "deployments", "my-deployment.yaml")
	content, err := os.ReadFile(yamlPath)
	require.NoError(t, err)

	contentStr := string(content)
	assert.Contains(t, contentStr, "apiVersion: apps/v1")
	assert.Contains(t, contentStr, "kind: Deployment")
}

func TestLogOutputPath(t *testing.T) {
	got := logOutputPath("/collection", "my-ns", "my-pod", "manager")
	want := "/collection/namespaces/my-ns/pods/my-pod/manager/manager/logs/current.log"
	assert.Equal(t, want, got)
}

func TestWritePodYAMLToLogDir(t *testing.T) {
	collectionDir := t.TempDir()
	scheme := buildTestScheme()

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-pod",
			Namespace: "test-ns",
		},
	}

	writePodYAMLToLogDir(collectionDir, pod, scheme)

	// omc logs looks for pod YAML at pods/<podName>/<podName>.yaml
	expectedPath := filepath.Join(collectionDir, "namespaces", "test-ns", "pods", "my-pod", "my-pod.yaml")
	assert.FileExists(t, expectedPath)

	content, err := os.ReadFile(expectedPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "apiVersion: v1")
	assert.Contains(t, string(content), "kind: Pod")
}

func TestWriteLogToFile(t *testing.T) {
	collectionDir := t.TempDir()
	clientset := fake.NewClientset()

	writeLogToFile(collectionDir, "test-ns", "my-pod", "manager", clientset.CoreV1().Pods("test-ns"))

	content, err := os.ReadFile(logOutputPath(collectionDir, "test-ns", "my-pod", "manager"))
	require.NoError(t, err)
	assert.Equal(t, "fake logs", string(content))
}

// The logs of a container that has not started yet cannot be read. The gather must go on with the other
// containers and resources instead of exiting.
func TestWriteLogToFileSkipsUnavailableLogs(t *testing.T) {
	collectionDir := t.TempDir()
	clientset := fake.NewClientset()
	clientset.PrependReactor("get", "pods/log", func(action cgtesting.Action) (bool, runtime.Object, error) {
		if action.GetNamespace() != "starting-ns" {
			return false, nil, nil
		}
		return true, nil, apierrors.NewBadRequest(`container "otc-container" in pod "starting-collector" is waiting to start: ContainerCreating`)
	})

	writeLogToFile(collectionDir, "starting-ns", "starting-collector", "otc-container", clientset.CoreV1().Pods("starting-ns"))
	writeLogToFile(collectionDir, "test-ns", "my-pod", "otc-container", clientset.CoreV1().Pods("test-ns"))

	assert.NoFileExists(t, logOutputPath(collectionDir, "starting-ns", "starting-collector", "otc-container"))
	content, err := os.ReadFile(logOutputPath(collectionDir, "test-ns", "my-pod", "otc-container"))
	require.NoError(t, err)
	assert.Equal(t, "fake logs", string(content))
}
