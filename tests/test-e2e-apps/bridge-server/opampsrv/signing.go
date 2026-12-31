// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package opampsrv

import (
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"os"
	"strings"

	"github.com/open-telemetry/opamp-go/signing"
)

// signingMaterial holds the signer and the PEM-encoded CA certificates that the e2e tests fetch.
type signingMaterial struct {
	signer         *signing.LocalSigner
	caPEM          []byte
	unrelatedCAPEM []byte
}

// newSigningMaterial generates a CA, a signing certificate for dnsNames, and an unrelated CA.
func newSigningMaterial(dnsNames []string) (*signingMaterial, error) {
	ca, caKey, err := signing.GenerateCA(signing.AlgorithmECDSAP256SHA256, signing.CertOptions{CommonName: "e2e-bridge-server-ca"})
	if err != nil {
		return nil, err
	}
	leaf, leafKey, err := signing.GenerateLeaf(signing.AlgorithmECDSAP256SHA256, ca, caKey, signing.CertOptions{
		CommonName: "e2e-bridge-server",
		DNSNames:   dnsNames,
	})
	if err != nil {
		return nil, err
	}
	signer, err := signing.NewLocalSigner(leafKey, []*x509.Certificate{leaf})
	if err != nil {
		return nil, err
	}
	unrelatedCA, _, err := signing.GenerateCA(signing.AlgorithmECDSAP256SHA256, signing.CertOptions{CommonName: "e2e-unrelated-ca"})
	if err != nil {
		return nil, err
	}
	return &signingMaterial{
		signer:         signer.WithRootCA(ca),
		caPEM:          pemCertificate(ca),
		unrelatedCAPEM: pemCertificate(unrelatedCA),
	}, nil
}

func pemCertificate(cert *x509.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
}

// signingDNSNames returns the host names from OPAMP_SIGNING_DNS_NAMES, a comma-separated list.
// Signing is off when the list is empty.
func signingDNSNames() []string {
	var names []string
	for name := range strings.SplitSeq(os.Getenv("OPAMP_SIGNING_DNS_NAMES"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func servePEM(pemBytes []byte) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/x-pem-file")
		_, _ = writer.Write(pemBytes)
	}
}
