// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package vap

// Availability holds the auto-detected ValidatingAdmissionPolicy API availability.
type Availability int

const (
	// Available represents the admissionregistration.k8s.io/v1 ValidatingAdmissionPolicy API is available.
	Available Availability = iota

	// NotAvailable represents the ValidatingAdmissionPolicy API is not available.
	NotAvailable
)

func (a Availability) String() string {
	return [...]string{"Available", "NotAvailable"}[a]
}
