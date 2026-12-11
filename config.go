// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package dnsobserver // import "github.com/pmarques/otel-dnsobserver"

import (
	"errors"
	"fmt"
	"time"

	"go.uber.org/multierr"
)

// Config defines configuration for the DNS observer extension.
type Config struct {
	// Hostnames is the list of DNS SRV hostnames to query.
	// Each entry should be a full SRV name, e.g. "_http._tcp.myservice.example.com".
	Hostnames []string `mapstructure:"hostnames"`

	// RefreshInterval determines the frequency at which the observer
	// polls DNS for updated SRV records. It is also used as the timeout
	// for each lookup.
	RefreshInterval time.Duration `mapstructure:"refresh_interval"`

	// prevent unkeyed literal initialization
	_ struct{}
}

func (config *Config) Validate() (errs error) {
	if len(config.Hostnames) == 0 {
		errs = multierr.Append(errs, errors.New("hostnames must be specified"))
	}
	seen := make(map[string]struct{}, len(config.Hostnames))
	for _, hostname := range config.Hostnames {
		if hostname == "" {
			errs = multierr.Append(errs, errors.New("hostnames must not contain empty entries"))
			continue
		}
		if _, ok := seen[hostname]; ok {
			errs = multierr.Append(errs, fmt.Errorf("duplicate hostname %q", hostname))
			continue
		}
		seen[hostname] = struct{}{}
	}
	if config.RefreshInterval <= 0 {
		errs = multierr.Append(errs, errors.New("refresh_interval must be greater than 0"))
	}
	return errs
}
