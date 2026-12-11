// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package dnsobserver // import "github.com/pmarques/otel-dnsobserver"

import "github.com/open-telemetry/opentelemetry-collector-contrib/extension/observer"

// DNSSrvType is the endpoint type of a DNS SRV record endpoint.
const DNSSrvType observer.EndpointType = "dns.srv"

var _ observer.EndpointDetails = (*DNSSrv)(nil)

// DNSSrv is a discovered DNS SRV record endpoint.
type DNSSrv struct {
	// Hostname is the original SRV query hostname.
	Hostname string
	// Target is the resolved target from the SRV record.
	Target string
	// Port is the port from the SRV record.
	Port uint16
	// Priority is the SRV record priority.
	Priority uint16
	// Weight is the SRV record weight.
	Weight uint16
}

// Env returns the endpoint environment of the DNS SRV record.
func (d *DNSSrv) Env() observer.EndpointEnv {
	return map[string]any{
		"hostname": d.Hostname,
		"target":   d.Target,
		"port":     d.Port,
		"priority": d.Priority,
		"weight":   d.Weight,
	}
}

// Type returns the endpoint type of the DNS SRV record.
func (*DNSSrv) Type() observer.EndpointType {
	return DNSSrvType
}
