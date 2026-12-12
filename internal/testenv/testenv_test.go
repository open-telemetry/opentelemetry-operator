// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package testenv

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLockBinaryAssetsDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "k8s")

	unlock, err := lockBinaryAssetsDirectory(dir)
	require.NoError(t, err)

	locked := make(chan error, 1)
	go func() {
		secondUnlock, lockErr := lockBinaryAssetsDirectory(dir)
		if lockErr == nil {
			secondUnlock()
		}
		locked <- lockErr
	}()

	select {
	case lockErr := <-locked:
		t.Fatalf("second lock call returned while the lock was held, error: %v", lockErr)
	case <-time.After(200 * time.Millisecond):
	}

	unlock()

	select {
	case lockErr := <-locked:
		require.NoError(t, lockErr)
	case <-time.After(10 * time.Second):
		t.Fatal("lock not taken after it was released")
	}
}
