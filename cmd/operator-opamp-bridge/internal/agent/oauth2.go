// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/config"
)

const (
	defaultOAuth2TokenRequestTimeout = 30 * time.Second
	defaultOAuth2ExpiryBuffer        = 5 * time.Minute
)

// credentialsFileTokenSource reads the credential files for every token request, so a rotated Secret is used.
type credentialsFileTokenSource struct {
	clientIDFile     string
	clientSecretFile string
	httpClient       *http.Client
	config           clientcredentials.Config
}

var _ oauth2.TokenSource = &credentialsFileTokenSource{}

func (s *credentialsFileTokenSource) Token() (*oauth2.Token, error) {
	if s.clientIDFile != "" {
		clientID, err := os.ReadFile(s.clientIDFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read oauth2.clientIdFile: %w", err)
		}
		s.config.ClientID = strings.TrimSpace(string(clientID))
	}
	clientSecret, err := os.ReadFile(s.clientSecretFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read oauth2.clientSecretFile: %w", err)
	}
	s.config.ClientSecret = strings.TrimSpace(string(clientSecret))
	return s.config.Token(context.WithValue(context.Background(), oauth2.HTTPClient, s.httpClient))
}

// newOAuth2HeaderFunc returns a function that sets the Authorization header to an OAuth2 access token.
// The OpAMP client calls it before each HTTP request and each WebSocket connection attempt.
func newOAuth2HeaderFunc(logger logr.Logger, cfg *config.OAuth2Config) func(http.Header) http.Header {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = defaultOAuth2TokenRequestTimeout
	}
	expiryBuffer := cfg.ExpiryBuffer
	if expiryBuffer == 0 {
		expiryBuffer = defaultOAuth2ExpiryBuffer
	}
	endpointParams := url.Values{}
	for key, value := range cfg.EndpointParams {
		endpointParams.Set(key, value)
	}
	// ReuseTokenSourceWithExpiry serializes calls to Token, so the token source is not used concurrently.
	tokenSource := oauth2.ReuseTokenSourceWithExpiry(nil, &credentialsFileTokenSource{
		clientIDFile:     cfg.ClientIDFile,
		clientSecretFile: cfg.ClientSecretFile,
		httpClient:       &http.Client{Timeout: timeout},
		config: clientcredentials.Config{
			ClientID:       cfg.ClientID,
			TokenURL:       cfg.TokenURL,
			Scopes:         cfg.Scopes,
			EndpointParams: endpointParams,
		},
	}, expiryBuffer)
	return func(header http.Header) http.Header {
		token, err := tokenSource.Token()
		if err != nil {
			// HeaderFunc cannot return an error, so the request is sent without the token.
			logger.Error(err, "failed to obtain OAuth2 access token")
			return header
		}
		header.Set("Authorization", token.Type()+" "+token.AccessToken)
		return header
	}
}
