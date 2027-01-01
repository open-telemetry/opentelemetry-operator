// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package proxy

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestOpAMPProxy_PlainHTTPAgent(t *testing.T) {
	proxyServer := NewOpAMPProxy(logr.Discard(), "localhost:0")
	require.NoError(t, proxyServer.Start())
	defer func() { require.NoError(t, proxyServer.Stop(context.Background())) }()
	url := "http://" + proxyServer.Addr().String() + "/v1/opamp"
	instanceId := uuid.New()

	send := func(msg *protobufs.AgentToServer) {
		body, err := proto.Marshal(msg)
		require.NoError(t, err)
		resp, err := http.Post(url, "application/x-protobuf", bytes.NewReader(body))
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}
	known := func() int { return len(proxyServer.GetHealth()) }

	send(&protobufs.AgentToServer{InstanceUid: instanceId[:]})
	assert.Equal(t, 1, known(), "agent should stay known after its request")

	proxyServer.expireHTTPAgents(time.Now())
	assert.Equal(t, 1, known(), "a recently seen agent should not expire")

	proxyServer.expireHTTPAgents(time.Now().Add(httpAgentTimeout + time.Second))
	assert.Equal(t, 0, known(), "a silent agent should expire")

	send(&protobufs.AgentToServer{InstanceUid: instanceId[:]})
	send(&protobufs.AgentToServer{InstanceUid: instanceId[:], AgentDisconnect: &protobufs.AgentDisconnect{}})
	assert.Equal(t, 0, known(), "an agent that says goodbye should be removed")

	proxyServer.mux.RLock()
	defer proxyServer.mux.RUnlock()
	assert.Empty(t, proxyServer.connections, "finished requests should not be kept")
	assert.Empty(t, proxyServer.httpLastSeen)
}
