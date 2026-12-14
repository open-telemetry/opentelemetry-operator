// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Package version holds the version of the Target Allocator binary.
// It is distinct from the operator's internal/version package, whose
// TargetAllocator() value is the default Target Allocator image version
// deployed by the operator.
package version

// version is set at build time via -ldflags.
var version = "unknown"

// Version returns the version of the Target Allocator binary.
func Version() string {
	return version
}
