// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package dnsobserver // import "github.com/pmarques/otel-dnsobserver"

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/extension"
	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/observer"
	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/observer/endpointswatcher"
)

var (
	_ extension.Extension = (*dnsObserver)(nil)
	_ observer.Observable = (*dnsObserver)(nil)
)

type dnsObserver struct {
	*endpointswatcher.EndpointsWatcher
}

// lookupSRVFunc is the function signature for DNS SRV lookups,
// allowing injection of a mock in tests.
type lookupSRVFunc func(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)

type dnsEndpointsLister struct {
	logger        *zap.Logger
	observerName  string
	hostnames     []string
	lookupSRV     lookupSRVFunc
	lookupTimeout time.Duration

	// mu serializes ListEndpoints calls, which the EndpointsWatcher can issue
	// concurrently (on the refresh ticker and when a new Notify subscribes).
	mu sync.Mutex
	// cached holds the last successfully resolved endpoints per hostname,
	// used when a lookup fails transiently.
	cached map[string][]observer.Endpoint
}

func newObserver(params extension.Settings, config *Config) (extension.Extension, error) {
	return newObserverWithLookup(params, config, net.DefaultResolver.LookupSRV)
}

func newObserverWithLookup(params extension.Settings, config *Config, lookup lookupSRVFunc) (extension.Extension, error) {
	lister := &dnsEndpointsLister{
		logger:        params.Logger,
		observerName:  params.ID.String(),
		hostnames:     config.Hostnames,
		lookupSRV:     lookup,
		lookupTimeout: config.RefreshInterval,
		cached:        make(map[string][]observer.Endpoint, len(config.Hostnames)),
	}
	h := &dnsObserver{
		EndpointsWatcher: endpointswatcher.New(
			lister,
			config.RefreshInterval,
			params.Logger,
		),
	}
	return h, nil
}

func (*dnsObserver) Start(context.Context, component.Host) error {
	return nil
}

func (d *dnsObserver) Shutdown(context.Context) error {
	d.StopListAndWatch()
	return nil
}

func (e *dnsEndpointsLister) ListEndpoints() []observer.Endpoint {
	e.mu.Lock()
	defer e.mu.Unlock()

	var endpoints []observer.Endpoint
	for _, hostname := range e.hostnames {
		hostEndpoints, err := e.resolve(hostname)
		if err != nil {
			e.logger.Warn("DNS SRV lookup failed, using cached results for hostname",
				zap.String("hostname", hostname), zap.Error(err))
			hostEndpoints = e.cached[hostname]
		} else {
			e.cached[hostname] = hostEndpoints
		}
		endpoints = append(endpoints, hostEndpoints...)
	}
	return endpoints
}

// resolve looks up the SRV records for hostname. A "not found" answer is not
// an error: it means the service has no instances and yields no endpoints.
func (e *dnsEndpointsLister) resolve(hostname string) ([]observer.Endpoint, error) {
	ctx, cancel := context.WithTimeout(context.Background(), e.lookupTimeout)
	defer cancel()

	_, records, err := e.lookupSRV(ctx, "", "", hostname)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return nil, nil
		}
		return nil, err
	}

	endpoints := make([]observer.Endpoint, 0, len(records))
	for _, srv := range records {
		endpoints = append(endpoints, observer.Endpoint{
			ID: observer.EndpointID(
				fmt.Sprintf("(%s)%s-%s-%d", e.observerName, hostname, srv.Target, srv.Port),
			),
			Target: net.JoinHostPort(srv.Target, strconv.Itoa(int(srv.Port))),
			Details: &DNSSrv{
				Hostname: hostname,
				Target:   srv.Target,
				Port:     srv.Port,
				Priority: srv.Priority,
				Weight:   srv.Weight,
			},
		})
	}
	return endpoints, nil
}
