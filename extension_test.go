// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package dnsobserver

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component/componenttest"
	"go.opentelemetry.io/collector/extension/extensiontest"

	"github.com/open-telemetry/opentelemetry-collector-contrib/extension/observer"
)

// fakeResolver is a lookupSRVFunc whose answers can be changed between calls.
type fakeResolver struct {
	mu      sync.Mutex
	records map[string][]*net.SRV
	errs    map[string]error
}

func newFakeResolver(records map[string][]*net.SRV) *fakeResolver {
	return &fakeResolver{records: records, errs: map[string]error{}}
}

func (f *fakeResolver) setRecords(name string, recs []*net.SRV) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records[name] = recs
	delete(f.errs, name)
}

func (f *fakeResolver) setErr(name string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errs[name] = err
}

func (f *fakeResolver) lookup(_ context.Context, _, _, name string) (string, []*net.SRV, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err, ok := f.errs[name]; ok {
		return "", nil, err
	}
	if recs, ok := f.records[name]; ok {
		return name, recs, nil
	}
	return "", nil, notFound(name)
}

func notFound(name string) error {
	return &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func errServFail(name string) error {
	return &net.DNSError{Err: "server misbehaving", Name: name, IsTemporary: true}
}

func newTestLister(t *testing.T, hostnames []string, lookup lookupSRVFunc) (*dnsObserver, *dnsEndpointsLister) {
	t.Helper()
	config := &Config{
		Hostnames:       hostnames,
		RefreshInterval: time.Second,
	}
	ext, err := newObserverWithLookup(extensiontest.NewNopSettings(typ), config, lookup)
	require.NoError(t, err)
	obs := ext.(*dnsObserver)
	return obs, obs.EndpointsLister.(*dnsEndpointsLister)
}

func targets(endpoints []observer.Endpoint) []string {
	out := make([]string, 0, len(endpoints))
	for _, e := range endpoints {
		out = append(out, e.Target)
	}
	return out
}

func TestDNSObserverDiscovery(t *testing.T) {
	hostname := "_http._tcp.myservice.example.com"
	resolver := newFakeResolver(map[string][]*net.SRV{
		hostname: {
			{Target: "node1.example.com.", Port: 8080, Priority: 10, Weight: 5},
			{Target: "node2.example.com.", Port: 9090, Priority: 20, Weight: 10},
		},
	})

	obs, lister := newTestLister(t, []string{hostname}, resolver.lookup)
	require.NoError(t, obs.Start(t.Context(), componenttest.NewNopHost()))
	defer func() { require.NoError(t, obs.Shutdown(t.Context())) }()

	endpoints := lister.ListEndpoints()
	require.Len(t, endpoints, 2)

	assert.Equal(t, observer.EndpointID("("+lister.observerName+")_http._tcp.myservice.example.com-node1.example.com.-8080"), endpoints[0].ID)
	assert.Equal(t, "node1.example.com.:8080", endpoints[0].Target)
	assert.Equal(t, DNSSrvType, endpoints[0].Details.Type())
	assert.Equal(t, &DNSSrv{
		Hostname: hostname,
		Target:   "node1.example.com.",
		Port:     8080,
		Priority: 10,
		Weight:   5,
	}, endpoints[0].Details)

	assert.Equal(t, "node2.example.com.:9090", endpoints[1].Target)
	assert.Equal(t, &DNSSrv{
		Hostname: hostname,
		Target:   "node2.example.com.",
		Port:     9090,
		Priority: 20,
		Weight:   10,
	}, endpoints[1].Details)
}

func TestDNSObserverMultipleHostnames(t *testing.T) {
	resolver := newFakeResolver(map[string][]*net.SRV{
		"_http._tcp.svc1.example.com": {
			{Target: "a.example.com.", Port: 80, Priority: 1, Weight: 1},
		},
		"_grpc._tcp.svc2.example.com": {
			{Target: "b.example.com.", Port: 443, Priority: 2, Weight: 2},
		},
	})

	_, lister := newTestLister(t, []string{
		"_http._tcp.svc1.example.com",
		"_grpc._tcp.svc2.example.com",
	}, resolver.lookup)

	assert.Equal(t, []string{"a.example.com.:80", "b.example.com.:443"}, targets(lister.ListEndpoints()))
}

func TestDNSObserverIPv6Target(t *testing.T) {
	resolver := newFakeResolver(map[string][]*net.SRV{
		"_http._tcp.svc.example.com": {
			{Target: "::1", Port: 8080},
		},
	})

	_, lister := newTestLister(t, []string{"_http._tcp.svc.example.com"}, resolver.lookup)

	assert.Equal(t, []string{"[::1]:8080"}, targets(lister.ListEndpoints()))
}

func TestDNSObserverNotFoundYieldsNoEndpoints(t *testing.T) {
	resolver := newFakeResolver(map[string][]*net.SRV{})

	_, lister := newTestLister(t, []string{"_http._tcp.missing.example.com"}, resolver.lookup)

	assert.Empty(t, lister.ListEndpoints())
}

func TestDNSObserverNotFoundRemovesEndpoints(t *testing.T) {
	hostname := "_http._tcp.myservice.example.com"
	resolver := newFakeResolver(map[string][]*net.SRV{
		hostname: {{Target: "node1.example.com.", Port: 8080}},
	})

	_, lister := newTestLister(t, []string{hostname}, resolver.lookup)

	require.Len(t, lister.ListEndpoints(), 1)

	// The service is deregistered: DNS answers NXDOMAIN.
	resolver.setErr(hostname, notFound(hostname))
	assert.Empty(t, lister.ListEndpoints())

	// A later transient failure must not bring back the removed endpoints.
	resolver.setErr(hostname, errServFail(hostname))
	assert.Empty(t, lister.ListEndpoints())
}

func TestDNSObserverTransientErrorUsesCache(t *testing.T) {
	hostname := "_http._tcp.myservice.example.com"
	resolver := newFakeResolver(map[string][]*net.SRV{
		hostname: {{Target: "node1.example.com.", Port: 8080}},
	})

	_, lister := newTestLister(t, []string{hostname}, resolver.lookup)

	assert.Equal(t, []string{"node1.example.com.:8080"}, targets(lister.ListEndpoints()))

	resolver.setErr(hostname, errServFail(hostname))
	assert.Equal(t, []string{"node1.example.com.:8080"}, targets(lister.ListEndpoints()))

	// Recovery picks up the new answer.
	resolver.setRecords(hostname, []*net.SRV{{Target: "node2.example.com.", Port: 9090}})
	assert.Equal(t, []string{"node2.example.com.:9090"}, targets(lister.ListEndpoints()))
}

func TestDNSObserverTransientErrorIsPerHostname(t *testing.T) {
	good := "_http._tcp.good.example.com"
	flaky := "_http._tcp.flaky.example.com"
	resolver := newFakeResolver(map[string][]*net.SRV{
		flaky: {{Target: "flaky1.example.com.", Port: 80}},
		good:  {{Target: "good1.example.com.", Port: 80}},
	})

	// The failing hostname is listed first, so a lookup failure must not stop
	// the remaining hostnames from being resolved.
	_, lister := newTestLister(t, []string{flaky, good}, resolver.lookup)

	assert.Equal(t, []string{"flaky1.example.com.:80", "good1.example.com.:80"}, targets(lister.ListEndpoints()))

	resolver.setErr(flaky, errServFail(flaky))
	resolver.setRecords(good, []*net.SRV{
		{Target: "good1.example.com.", Port: 80},
		{Target: "good2.example.com.", Port: 80},
	})

	assert.Equal(t,
		[]string{"flaky1.example.com.:80", "good1.example.com.:80", "good2.example.com.:80"},
		targets(lister.ListEndpoints()),
	)
}

func TestDNSObserverTransientErrorWithoutCache(t *testing.T) {
	hostname := "_http._tcp.myservice.example.com"
	resolver := newFakeResolver(map[string][]*net.SRV{})
	resolver.setErr(hostname, errors.New("connection refused"))

	_, lister := newTestLister(t, []string{hostname}, resolver.lookup)

	assert.Empty(t, lister.ListEndpoints())
}

func TestDNSObserverLookupHasTimeout(t *testing.T) {
	var deadline time.Time
	var hasDeadline bool
	lookup := func(ctx context.Context, _, _, name string) (string, []*net.SRV, error) {
		deadline, hasDeadline = ctx.Deadline()
		return name, nil, nil
	}

	_, lister := newTestLister(t, []string{"_http._tcp.svc.example.com"}, lookup)
	start := time.Now()
	lister.ListEndpoints()

	require.True(t, hasDeadline)
	assert.WithinDuration(t, start.Add(time.Second), deadline, 500*time.Millisecond)
}

func TestDNSObserverEndpointEnv(t *testing.T) {
	resolver := newFakeResolver(map[string][]*net.SRV{
		"_http._tcp.svc.example.com": {
			{Target: "node1.example.com.", Port: 8080, Priority: 10, Weight: 5},
		},
	})

	_, lister := newTestLister(t, []string{"_http._tcp.svc.example.com"}, resolver.lookup)
	endpoints := lister.ListEndpoints()
	require.Len(t, endpoints, 1)

	env, err := endpoints[0].Env()
	require.NoError(t, err)
	assert.Equal(t, "node1.example.com.:8080", env["endpoint"])
	assert.Equal(t, "dns.srv", env["type"])
	assert.Equal(t, "node1.example.com.", env["host"])
	assert.Equal(t, uint16(8080), env["port"])
	assert.Equal(t, "_http._tcp.svc.example.com", env["hostname"])
	assert.Equal(t, "node1.example.com.", env["target"])
	assert.Equal(t, uint16(10), env["priority"])
	assert.Equal(t, uint16(5), env["weight"])
}

// mockNotify records the endpoints it is notified about.
type mockNotify struct {
	mu    sync.Mutex
	added []observer.Endpoint
}

func (*mockNotify) ID() observer.NotifyID { return "mock" }

func (m *mockNotify) OnAdd(added []observer.Endpoint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.added = append(m.added, added...)
}

func (*mockNotify) OnRemove([]observer.Endpoint) {}

func (*mockNotify) OnChange([]observer.Endpoint) {}

func TestDNSObserverListAndWatch(t *testing.T) {
	resolver := newFakeResolver(map[string][]*net.SRV{
		"_http._tcp.svc.example.com": {{Target: "node1.example.com.", Port: 8080}},
	})

	obs, _ := newTestLister(t, []string{"_http._tcp.svc.example.com"}, resolver.lookup)
	require.NoError(t, obs.Start(t.Context(), componenttest.NewNopHost()))

	notify := &mockNotify{}
	obs.ListAndWatch(notify)
	obs.Unsubscribe(notify)
	require.NoError(t, obs.Shutdown(t.Context()))

	notify.mu.Lock()
	defer notify.mu.Unlock()
	assert.Equal(t, []string{"node1.example.com.:8080"}, targets(notify.added))
}
