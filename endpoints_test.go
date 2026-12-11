// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package dnsobserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/observer"
)

func TestDNSSrvEndpointEnv(t *testing.T) {
	endpoint := observer.Endpoint{
		ID:     observer.EndpointID("dns_srv_endpoint_id"),
		Target: "node1.example.com.:8080",
		Details: &DNSSrv{
			Hostname: "_http._tcp.myservice.example.com",
			Target:   "node1.example.com.",
			Port:     8080,
			Priority: 10,
			Weight:   5,
		},
	}

	env, err := endpoint.Env()
	require.NoError(t, err)
	assert.Equal(t, observer.EndpointEnv{
		"type":     "dns.srv",
		"id":       "dns_srv_endpoint_id",
		"endpoint": "node1.example.com.:8080",
		"hostname": "_http._tcp.myservice.example.com",
		"target":   "node1.example.com.",
		"port":     uint16(8080),
		"priority": uint16(10),
		"weight":   uint16(5),
		"host":     "node1.example.com.",
	}, env)
}
