// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package proxy

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	"github.com/oklog/ulid/v2"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/open-telemetry/opamp-go/server"
	"github.com/open-telemetry/opamp-go/server/types"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/logger"
)

// A plain HTTP agent has no long-lived connection, so it is forgotten once it stops polling.
// The OpAMP default polling interval is 30s.
const (
	httpAgentTimeout       = 5 * time.Minute
	httpAgentCheckInterval = 30 * time.Second
)

type Server interface {
	GetAgentsByHostname() map[string]uuid.UUID
	GetConfigurations() map[uuid.UUID]*protobufs.EffectiveConfig
	GetHealth() map[uuid.UUID]*protobufs.ComponentHealth
	HasUpdates() <-chan struct{}
}

var _ Server = &OpAMPProxy{}

type OpAMPProxy struct {
	server.OpAMPServer

	// endpoint for service
	endpoint string

	// logger
	logger logr.Logger

	// updatesChan indicates if there any new agents
	updatesChan chan struct{}
	// internal state
	mux        sync.RWMutex
	agentsById map[uuid.UUID]*Agent
	// agentsByHostName allows a lookup for an agent instance ID based on its hostname.
	// Canonically, host.name is set to the kubernetes pod name.
	agentsByHostName map[string]uuid.UUID
	// connections map is required because that's the only way we know to remove an agent.
	connections map[types.Connection]map[uuid.UUID]bool
	// httpLastSeen holds the last message time of agents that use plain HTTP.
	httpLastSeen map[uuid.UUID]time.Time
	done         chan struct{}
	stopOnce     sync.Once
}

func NewOpAMPProxy(l logr.Logger, endpoint string) *OpAMPProxy {
	return &OpAMPProxy{
		logger:           l,
		OpAMPServer:      server.New(logger.NewLogger(l)),
		endpoint:         endpoint,
		agentsById:       map[uuid.UUID]*Agent{},
		agentsByHostName: map[string]uuid.UUID{},
		connections:      map[types.Connection]map[uuid.UUID]bool{},
		updatesChan:      make(chan struct{}, 1),
		httpLastSeen:     map[uuid.UUID]time.Time{},
		done:             make(chan struct{}),
	}
}

func (s *OpAMPProxy) Start() error {
	settings := server.StartSettings{
		Settings: server.Settings{
			CustomCapabilities: []string{},
			Callbacks: types.Callbacks{
				OnConnecting: s.onConnecting,
			},
		},
		ListenEndpoint: s.endpoint,
		HTTPMiddleware: otelhttp.NewMiddleware("/v1/opamp"),
	}
	// TODO: In the future we will probably want some TLS configuration.
	// tlsConfig, err := internal.CreateServerTLSConfig(
	// 	"../../certs/certs/ca.cert.pem",
	// 	"../../certs/server_certs/server.cert.pem",
	// 	"../../certs/server_certs/server.key.pem",
	// )
	// if err != nil {
	// 	srv.logger.Debugf(context.Background(), "Could not load TLS config, working without TLS: %v", err.Error())
	// }
	// settings.TLSConfig = tlsConfig
	s.logger.Info("starting opamp server", "address", s.endpoint)
	if err := s.OpAMPServer.Start(settings); err != nil {
		return err
	}
	go s.expireHTTPAgentsLoop()
	return nil
}

func (s *OpAMPProxy) Stop(ctx context.Context) error {
	s.stopOnce.Do(func() { close(s.done) })
	return s.OpAMPServer.Stop(ctx)
}

func (s *OpAMPProxy) onConnecting(req *http.Request) types.ConnectionResponse {
	callbacks := types.ConnectionCallbacks{
		OnMessage:         s.onMessage,
		OnConnectionClose: s.onDisconnect,
	}
	// opamp-go uses the content type to tell a plain HTTP request from a WebSocket upgrade.
	if req.Header.Get("Content-Type") == "application/x-protobuf" {
		callbacks.OnMessage = s.onHTTPMessage
		callbacks.OnConnectionClose = s.onHTTPRequestDone
	}
	return types.ConnectionResponse{Accept: true, ConnectionCallbacks: callbacks}
}

func (s *OpAMPProxy) onHTTPMessage(ctx context.Context, conn types.Connection, msg *protobufs.AgentToServer) *protobufs.ServerToAgent {
	response := s.onMessage(ctx, conn, msg)
	instanceId, err := getInstanceId(msg)
	if err != nil {
		return response
	}
	s.mux.Lock()
	defer s.mux.Unlock()
	if msg.AgentDisconnect != nil {
		s.removeAgent(instanceId)
	} else {
		s.httpLastSeen[instanceId] = time.Now()
	}
	return response
}

// onHTTPRequestDone runs after every plain HTTP request. The agent is still there.
func (s *OpAMPProxy) onHTTPRequestDone(conn types.Connection) {
	s.mux.Lock()
	defer s.mux.Unlock()
	delete(s.connections, conn)
}

func (s *OpAMPProxy) expireHTTPAgentsLoop() {
	ticker := time.NewTicker(httpAgentCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case now := <-ticker.C:
			s.expireHTTPAgents(now)
		}
	}
}

func (s *OpAMPProxy) expireHTTPAgents(now time.Time) {
	s.mux.Lock()
	defer s.mux.Unlock()
	for instanceId, seen := range s.httpLastSeen {
		if now.Sub(seen) > httpAgentTimeout {
			s.removeAgent(instanceId)
		}
	}
}

// removeAgent must be called with s.mux held.
func (s *OpAMPProxy) removeAgent(instanceId uuid.UUID) {
	delete(s.httpLastSeen, instanceId)
	agent, ok := s.agentsById[instanceId]
	if !ok {
		return
	}
	if hostName := agent.GetHostname(); s.agentsByHostName[hostName] == instanceId {
		delete(s.agentsByHostName, hostName)
	}
	delete(s.agentsById, instanceId)
	s.signalUpdate()
}

func (s *OpAMPProxy) onDisconnect(conn types.Connection) {
	s.mux.Lock()
	defer s.mux.Unlock()

	for instanceId := range s.connections[conn] {
		agent, ok := s.agentsById[instanceId]
		if !ok {
			continue
		}
		if hostName := agent.GetHostname(); hostName != "" {
			delete(s.agentsByHostName, hostName)
		}
		delete(s.agentsById, instanceId)
	}
	delete(s.connections, conn)
	// Tell listeners to get updates.
	s.signalUpdate()
}

func (s *OpAMPProxy) onMessage(_ context.Context, conn types.Connection, msg *protobufs.AgentToServer) *protobufs.ServerToAgent {
	// Start building the response.
	response := &protobufs.ServerToAgent{}

	instanceId, err := getInstanceId(msg)
	if err != nil {
		s.logger.Error(err, "failed to get instance id")
		response.ErrorResponse = &protobufs.ServerErrorResponse{
			ErrorMessage: err.Error(),
		}
		return response
	}
	s.logger.V(5).Info("received message", "instance ID", instanceId)

	agentUpdated := false
	s.mux.Lock()
	delete(s.httpLastSeen, instanceId)
	if _, ok := s.agentsById[instanceId]; !ok {
		s.agentsById[instanceId] = NewAgent(s.logger.WithValues("instanceId", instanceId.String()), instanceId, conn)
		// Ensure the Agent's instance id is associated with the connection.
		if s.connections[conn] == nil {
			s.connections[conn] = map[uuid.UUID]bool{}
		}
		s.connections[conn][instanceId] = true
		agentUpdated = true
	}
	agentUpdated = s.agentsById[instanceId].UpdateStatus(msg, response) || agentUpdated
	if hostName := s.agentsById[instanceId].GetHostname(); hostName != "" {
		s.agentsByHostName[hostName] = instanceId
	}
	s.mux.Unlock()
	if agentUpdated {
		s.signalUpdate()
	}
	// Send the response back to the Agent.
	return response
}

func (s *OpAMPProxy) signalUpdate() {
	select {
	case s.updatesChan <- struct{}{}:
	default:
	}
}

// GetConfigurations implements Server.
func (s *OpAMPProxy) GetConfigurations() map[uuid.UUID]*protobufs.EffectiveConfig {
	s.mux.RLock()
	defer s.mux.RUnlock()
	toReturn := make(map[uuid.UUID]*protobufs.EffectiveConfig, len(s.agentsById))
	for i, agent := range s.agentsById {
		toReturn[i] = agent.GetConfiguration()
	}
	return toReturn
}

// GetHealth implements Server.
func (s *OpAMPProxy) GetHealth() map[uuid.UUID]*protobufs.ComponentHealth {
	s.mux.RLock()
	defer s.mux.RUnlock()
	toReturn := make(map[uuid.UUID]*protobufs.ComponentHealth, len(s.agentsById))
	for i, agent := range s.agentsById {
		toReturn[i] = agent.GetHealth()
	}
	return toReturn
}

// GetAgentsByHostname implements Server.
func (s *OpAMPProxy) GetAgentsByHostname() map[string]uuid.UUID {
	s.mux.RLock()
	defer s.mux.RUnlock()
	toReturn := make(map[string]uuid.UUID, len(s.agentsByHostName))
	maps.Copy(toReturn, s.agentsByHostName)
	return toReturn
}

// HasUpdates implements Server.
func (s *OpAMPProxy) HasUpdates() <-chan struct{} {
	return s.updatesChan
}

func getInstanceId(msg *protobufs.AgentToServer) (uuid.UUID, error) {
	var instanceId uuid.UUID

	switch {
	case len(msg.InstanceUid) == 26:
		// This is an old-style ULID.
		u, err := ulid.Parse(string(msg.InstanceUid))
		if err != nil {
			return instanceId, err
		}
		instanceId = uuid.UUID(u)
	case len(msg.InstanceUid) == 16:
		// This is a 16 byte, new style UID.
		instanceId = uuid.UUID(msg.InstanceUid)
	default:
		return instanceId, errors.New("invalid length of msg.InstanceUid")
	}
	return instanceId, nil
}
