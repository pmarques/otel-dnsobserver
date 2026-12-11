// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package dnsobserver

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFactory(t *testing.T) {
	factory := NewFactory()
	require.Equal(t, "dns_observer", factory.Type().String())

	cfg := factory.CreateDefaultConfig().(*Config)
	assert.Equal(t, 5*time.Second, cfg.RefreshInterval)
	assert.Empty(t, cfg.Hostnames)
}
