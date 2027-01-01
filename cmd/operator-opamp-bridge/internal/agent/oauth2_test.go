// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/config"
)

// fakeTokenServer issues an access token made of the client ID, the client secret and the audience parameter.
type fakeTokenServer struct {
	expiresIn int
	delay     time.Duration
	requests  atomic.Int32
}

func (s *fakeTokenServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	time.Sleep(s.delay)
	s.requests.Add(1)
	clientID, clientSecret, _ := r.BasicAuth()
	accessToken := clientID + ":" + clientSecret
	if audience := r.PostFormValue("audience"); audience != "" {
		accessToken += "/" + audience
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": accessToken,
		"token_type":   "bearer",
		"expires_in":   s.expiresIn,
	})
}

func newTestOAuth2Config(t *testing.T, tokenURL string) *config.OAuth2Config {
	clientSecretFile := filepath.Join(t.TempDir(), "client-secret")
	require.NoError(t, os.WriteFile(clientSecretFile, []byte("secret-1\n"), 0o600))
	return &config.OAuth2Config{
		ClientID:         "opamp-bridge",
		ClientSecretFile: clientSecretFile,
		TokenURL:         tokenURL,
	}
}

func TestNewOAuth2HeaderFunc_SetsAuthorizationHeader(t *testing.T) {
	tokenServer := &fakeTokenServer{expiresIn: 3600}
	server := httptest.NewServer(tokenServer)
	defer server.Close()

	oauth2Config := newTestOAuth2Config(t, server.URL)
	oauth2Config.EndpointParams = map[string]string{"audience": "opamp-server"}
	headerFunc := newOAuth2HeaderFunc(logr.Discard(), oauth2Config)

	header := headerFunc(http.Header{"X-Test-Header": []string{"header-value"}})
	assert.Equal(t, "Bearer opamp-bridge:secret-1/opamp-server", header.Get("Authorization"))
	assert.Equal(t, "header-value", header.Get("X-Test-Header"))

	header = headerFunc(http.Header{})
	assert.Equal(t, "Bearer opamp-bridge:secret-1/opamp-server", header.Get("Authorization"))
	assert.Equal(t, int32(1), tokenServer.requests.Load(), "a valid token is reused")
}

func TestNewOAuth2HeaderFunc_RenewsTokenWithRotatedClientSecret(t *testing.T) {
	tokenServer := &fakeTokenServer{expiresIn: 3600}
	server := httptest.NewServer(tokenServer)
	defer server.Close()

	oauth2Config := newTestOAuth2Config(t, server.URL)
	// An expiry buffer longer than the token lifetime makes every call request a new token.
	oauth2Config.ExpiryBuffer = 2 * time.Hour
	headerFunc := newOAuth2HeaderFunc(logr.Discard(), oauth2Config)

	assert.Equal(t, "Bearer opamp-bridge:secret-1", headerFunc(http.Header{}).Get("Authorization"))

	require.NoError(t, os.WriteFile(oauth2Config.ClientSecretFile, []byte("secret-2\n"), 0o600))
	assert.Equal(t, "Bearer opamp-bridge:secret-2", headerFunc(http.Header{}).Get("Authorization"))
	assert.Equal(t, int32(2), tokenServer.requests.Load(), "a token that expires within the expiry buffer is renewed")
}

func TestNewOAuth2HeaderFunc_ReadsClientIDFile(t *testing.T) {
	tokenServer := &fakeTokenServer{expiresIn: 3600}
	server := httptest.NewServer(tokenServer)
	defer server.Close()

	oauth2Config := newTestOAuth2Config(t, server.URL)
	oauth2Config.ClientID = ""
	oauth2Config.ClientIDFile = filepath.Join(t.TempDir(), "client-id")
	require.NoError(t, os.WriteFile(oauth2Config.ClientIDFile, []byte("client-1\n"), 0o600))
	headerFunc := newOAuth2HeaderFunc(logr.Discard(), oauth2Config)

	assert.Equal(t, "Bearer client-1:secret-1", headerFunc(http.Header{}).Get("Authorization"))
}

func TestNewOAuth2HeaderFunc_MissingClientSecretFile(t *testing.T) {
	tokenServer := &fakeTokenServer{expiresIn: 3600}
	server := httptest.NewServer(tokenServer)
	defer server.Close()

	oauth2Config := newTestOAuth2Config(t, server.URL)
	oauth2Config.ClientSecretFile = filepath.Join(t.TempDir(), "missing")
	headerFunc := newOAuth2HeaderFunc(logr.Discard(), oauth2Config)

	header := headerFunc(http.Header{"X-Test-Header": []string{"header-value"}})
	assert.Empty(t, header.Get("Authorization"))
	assert.Equal(t, "header-value", header.Get("X-Test-Header"))
	assert.Zero(t, tokenServer.requests.Load())
}

func TestNewOAuth2HeaderFunc_Timeout(t *testing.T) {
	tokenServer := &fakeTokenServer{expiresIn: 3600, delay: 200 * time.Millisecond}
	server := httptest.NewServer(tokenServer)
	defer server.Close()

	oauth2Config := newTestOAuth2Config(t, server.URL)
	oauth2Config.Timeout = 50 * time.Millisecond
	headerFunc := newOAuth2HeaderFunc(logr.Discard(), oauth2Config)

	assert.Empty(t, headerFunc(http.Header{}).Get("Authorization"))
}
