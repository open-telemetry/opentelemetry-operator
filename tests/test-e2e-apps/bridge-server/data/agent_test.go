// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package data

import (
	"bytes"
	"context"
	"net"
	"testing"

	"github.com/google/uuid"
	"github.com/open-telemetry/opamp-go/protobufs"
)

type recordingConnection struct {
	sent []*protobufs.ServerToAgent
}

func (*recordingConnection) Connection() net.Conn { return nil }

func (c *recordingConnection) Send(_ context.Context, message *protobufs.ServerToAgent) error {
	c.sent = append(c.sent, message)
	return nil
}

func (*recordingConnection) Disconnect() error { return nil }

func TestSendToAgentSetsInstanceUid(t *testing.T) {
	instanceID := uuid.New()
	conn := &recordingConnection{}
	agent := NewAgent(InstanceId(instanceID), conn)

	agent.SendToAgent(&protobufs.ServerToAgent{Command: &protobufs.ServerToAgentCommand{Type: protobufs.CommandType_CommandType_Restart}})

	if len(conn.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(conn.sent))
	}
	if !bytes.Equal(conn.sent[0].InstanceUid, instanceID[:]) {
		t.Fatalf("InstanceUid = %x, want %x", conn.sent[0].InstanceUid, instanceID[:])
	}
}
