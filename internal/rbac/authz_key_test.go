// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	kubeTesting "k8s.io/client-go/testing"
)

func TestSecretAuthorizationKeySourceCreatesKey(t *testing.T) {
	client := k8sfake.NewClientset()
	src := NewSecretAuthorizationKeySource(client, "op-ns", "op-authz")

	key, err := src.AuthorizationKey(context.Background())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(key), MinAuthorizationKeyLen, "a freshly created key must be at least the minimum length")

	// The key is persisted so the other deployment (webhook vs controller) reads the same value.
	sec, err := client.CoreV1().Secrets("op-ns").Get(context.Background(), "op-authz", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, key, sec.Data[authorizationKeyField])
}

func TestSecretAuthorizationKeySourceIsStable(t *testing.T) {
	client := k8sfake.NewClientset()
	src := NewSecretAuthorizationKeySource(client, "op-ns", "op-authz")

	first, err := src.AuthorizationKey(context.Background())
	require.NoError(t, err)
	second, err := src.AuthorizationKey(context.Background())
	require.NoError(t, err)
	assert.Equal(t, first, second, "repeated calls must return the same key")
}

func TestSecretAuthorizationKeySourceAdoptsExisting(t *testing.T) {
	existing := bytes.Repeat([]byte{9}, MinAuthorizationKeyLen)
	client := k8sfake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "op-authz", Namespace: "op-ns"},
		Data:       map[string][]byte{authorizationKeyField: existing},
	})
	src := NewSecretAuthorizationKeySource(client, "op-ns", "op-authz")

	key, err := src.AuthorizationKey(context.Background())
	require.NoError(t, err)
	assert.Equal(t, existing, key, "an existing key must be adopted, not overwritten")
}

func TestSecretAuthorizationKeySourceAdoptsOnCreateRace(t *testing.T) {
	// The split OpenShift deployment runs the webhook and the controller as separate pods that
	// both get-or-create the key. Simulate losing the create race: Get first returns NotFound,
	// Create returns AlreadyExists, and the second Get returns the winner's key.
	existing := bytes.Repeat([]byte{7}, MinAuthorizationKeyLen)
	client := k8sfake.NewClientset()
	gets := 0
	client.PrependReactor("get", "secrets", func(_ kubeTesting.Action) (bool, runtime.Object, error) {
		gets++
		if gets == 1 {
			return true, nil, apierrors.NewNotFound(corev1.Resource("secrets"), "op-authz")
		}
		return true, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "op-authz", Namespace: "op-ns"},
			Data:       map[string][]byte{authorizationKeyField: existing},
		}, nil
	})
	client.PrependReactor("create", "secrets", func(_ kubeTesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewAlreadyExists(corev1.Resource("secrets"), "op-authz")
	})
	src := NewSecretAuthorizationKeySource(client, "op-ns", "op-authz")

	key, err := src.AuthorizationKey(context.Background())
	require.NoError(t, err)
	assert.Equal(t, existing, key, "on an AlreadyExists race the stored key must be adopted")
}

func TestSecretAuthorizationKeySourceRejectsMalformedSecret(t *testing.T) {
	client := k8sfake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "op-authz", Namespace: "op-ns"},
		Data:       map[string][]byte{authorizationKeyField: []byte("too-short")},
	})
	src := NewSecretAuthorizationKeySource(client, "op-ns", "op-authz")

	_, err := src.AuthorizationKey(context.Background())
	require.Error(t, err, "a key secret with a too-short value must be an error, never silently treated as usable")
}
