// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package opampsrv

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/open-telemetry/opamp-go/signing"
)

func TestSigningMaterial(t *testing.T) {
	const host = "e2e-test-app-bridge-server"
	material, err := newSigningMaterial([]string{host})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	payload := []byte("payload")
	result, err := material.signer.Sign(ctx, payload)
	if err != nil {
		t.Fatal(err)
	}

	verifier, err := signing.VerifierFromPEM(material.caPEM)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := verifier.ValidateChain(ctx, result.ChainDER, time.Now(), host)
	if err != nil {
		t.Fatalf("chain does not validate against the served CA: %v", err)
	}
	if err = verifier.Verify(ctx, result.Payload, result.Signature, cert); err != nil {
		t.Fatalf("signature does not verify: %v", err)
	}

	unrelatedVerifier, err := signing.VerifierFromPEM(material.unrelatedCAPEM)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = unrelatedVerifier.ValidateChain(ctx, result.ChainDER, time.Now(), host); err == nil {
		t.Fatal("chain validates against the unrelated CA")
	}

	anchorPEM, err := material.signer.TrustAnchorPEM(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(anchorPEM, material.caPEM) {
		t.Fatal("TOFU anchor differs from the served CA")
	}
}

func TestSigningDNSNames(t *testing.T) {
	t.Setenv("OPAMP_SIGNING_DNS_NAMES", " first, ,second ")
	got := signingDNSNames()
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("signingDNSNames() = %q", got)
	}
}
