// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sidecar

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/open-telemetry/opentelemetry-operator/internal/config"
)

func TestMutatorName(t *testing.T) {
	assert.Equal(t, "sidecar", NewMutator(logger, config.New(), nil).Name())
}
