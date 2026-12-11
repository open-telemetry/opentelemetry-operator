// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"context"
	"crypto/rand"
	"fmt"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// authorizationKeyField is the key within the authorization-key Secret that holds the HMAC key.
const authorizationKeyField = "key"

// authorizationKeyRefreshInterval is how long a key is cached before the Secret is read again, so
// that the webhook and the controller pick up a replaced key.
const authorizationKeyRefreshInterval = 5 * time.Minute

// AuthorizationKeySource provides the key of the authorization stamp (see
// AuthorizedRulesAnnotation). The webhook and the controller must resolve the same key.
type AuthorizationKeySource interface {
	AuthorizationKey(ctx context.Context) ([]byte, error)
}

// SecretAuthorizationKeySource reads the authorization key from a Secret, creating the Secret with
// a random key when it does not exist. It uses a clientset instead of the cached client, so that no
// Secret informer is started.
type SecretAuthorizationKeySource struct {
	client    kubernetes.Interface
	namespace string
	name      string

	mu       sync.Mutex
	key      []byte
	loadedAt time.Time
}

// NewSecretAuthorizationKeySource returns a source backed by the named Secret in namespace.
func NewSecretAuthorizationKeySource(client kubernetes.Interface, namespace, name string) *SecretAuthorizationKeySource {
	return &SecretAuthorizationKeySource{client: client, namespace: namespace, name: name}
}

// AuthorizationKey returns the key, reading the Secret at most every
// authorizationKeyRefreshInterval. When a read fails, the previously read key is returned.
func (s *SecretAuthorizationKeySource) AuthorizationKey(ctx context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.key) >= MinAuthorizationKeyLen && time.Since(s.loadedAt) < authorizationKeyRefreshInterval {
		return s.key, nil
	}

	key, err := s.loadLocked(ctx)
	if err != nil {
		if len(s.key) >= MinAuthorizationKeyLen {
			return s.key, nil
		}
		return nil, err
	}
	return key, nil
}

// loadLocked reads or creates the Secret and caches its key. The caller holds s.mu.
func (s *SecretAuthorizationKeySource) loadLocked(ctx context.Context) ([]byte, error) {
	sec, err := s.client.CoreV1().Secrets(s.namespace).Get(ctx, s.name, metav1.GetOptions{})
	if err == nil {
		return s.adoptLocked(sec.Data[authorizationKeyField])
	}
	if !apierrors.IsNotFound(err) {
		return nil, fmt.Errorf("unable to read authorization key secret %s/%s: %w", s.namespace, s.name, err)
	}

	key := make([]byte, MinAuthorizationKeyLen)
	if _, randErr := rand.Read(key); randErr != nil {
		return nil, fmt.Errorf("unable to generate authorization key: %w", randErr)
	}
	created, err := s.client.CoreV1().Secrets(s.namespace).Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: s.name, Namespace: s.namespace},
		Type:       corev1.SecretTypeOpaque,
		Data:       map[string][]byte{authorizationKeyField: key},
	}, metav1.CreateOptions{})
	if err == nil {
		return s.adoptLocked(created.Data[authorizationKeyField])
	}
	if apierrors.IsAlreadyExists(err) {
		// The webhook or the controller created it concurrently.
		sec, getErr := s.client.CoreV1().Secrets(s.namespace).Get(ctx, s.name, metav1.GetOptions{})
		if getErr != nil {
			return nil, fmt.Errorf("unable to read authorization key secret %s/%s after create race: %w", s.namespace, s.name, getErr)
		}
		return s.adoptLocked(sec.Data[authorizationKeyField])
	}
	return nil, fmt.Errorf("unable to create authorization key secret %s/%s: %w", s.namespace, s.name, err)
}

// adoptLocked validates and caches key. The caller holds s.mu.
func (s *SecretAuthorizationKeySource) adoptLocked(key []byte) ([]byte, error) {
	if len(key) < MinAuthorizationKeyLen {
		return nil, fmt.Errorf("authorization key secret %s/%s has no usable %q value (need at least %d bytes)",
			s.namespace, s.name, authorizationKeyField, MinAuthorizationKeyLen)
	}
	s.key = key
	s.loadedAt = time.Now()
	return key, nil
}
