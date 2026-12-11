# DNS Observer Extension

| Status    |                |
| --------- | -------------- |
| Stability | [development]  |

[development]: https://github.com/open-telemetry/opentelemetry-collector/blob/main/docs/component-stability.md#development

The `dns_observer` discovers endpoints by performing DNS SRV record lookups. It periodically queries the configured hostnames and emits endpoints for each resolved SRV record, making it suitable for service discovery in environments that use DNS SRV records (e.g. Consul, Mesos-DNS, or any RFC 2782 compliant DNS setup).

## Configuration

```yaml
extensions:
  dns_observer:
    hostnames:
      - _http._tcp.myservice.example.com
      - _grpc._tcp.another.example.com
    refresh_interval: 10s
```

### `hostnames`

**Required.** A list of DNS SRV hostnames to query. Each entry should be a fully qualified SRV record name.

### `refresh_interval`

Determines how often DNS SRV records are polled for changes. It is also used as the timeout for each lookup.

default: `5s`

## Endpoint Variables

Endpoint variables exposed by this observer are as follows.

| Variable | Description                                                                 |
|----------|-----------------------------------------------------------------------------|
| type     | `"dns.srv"`                                                                 |
| endpoint | resolved target host and port, e.g. `host.example.com.:8080`                |
| host     | resolved target host, e.g. `host.example.com.`                              |
| port     | port number from the SRV record                                             |
| hostname | the original SRV query hostname                                             |
| target   | the resolved target from the SRV record                                     |
| priority | SRV record priority                                                         |
| weight   | SRV record weight                                                           |

Targets are reported exactly as returned by DNS, so they are fully qualified and keep the trailing dot
(e.g. `host.example.com.`).

## Lookup failures

- If a hostname returns no records (`NXDOMAIN`), its endpoints are removed.
- If a lookup fails for any other reason (e.g. a timeout or `SERVFAIL`), the last known endpoints for
  that hostname are kept until a later lookup succeeds. Other hostnames are not affected.

The `resource_attributes` option of the `receiver_creator` does not support the `dns.srv` endpoint type yet.

## Example with Receiver Creator

```yaml
extensions:
  dns_observer:
    hostnames:
      - _http._tcp.myservice.example.com
    refresh_interval: 10s

receivers:
  receiver_creator:
    watch_observers: [dns_observer]
    receivers:
      prometheus_simple:
        rule: type == "dns.srv"
        config:
          endpoint: '`endpoint`'
```
