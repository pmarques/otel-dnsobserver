// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package dnsobserver

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/confmap/confmaptest"

	"github.com/pmarques/otel-dnsobserver/internal/metadata"
)

func TestLoadConfig(t *testing.T) {
	cm, err := confmaptest.LoadConf(filepath.Join("testdata", "config.yaml"))
	require.NoError(t, err)

	tests := []struct {
		id       component.ID
		expected component.Config
	}{
		{
			id: component.NewIDWithName(metadata.Type, ""),
			expected: &Config{
				RefreshInterval: 5 * time.Second,
			},
		},
		{
			id: component.NewIDWithName(metadata.Type, "all_settings"),
			expected: &Config{
				Hostnames: []string{
					"_http._tcp.myservice.example.com",
					"_grpc._tcp.myservice.example.com",
				},
				RefreshInterval: 20 * time.Second,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.id.String(), func(t *testing.T) {
			factory := NewFactory()
			cfg := factory.CreateDefaultConfig()
			sub, err := cm.Sub(tt.id.String())
			require.NoError(t, err)
			require.NoError(t, sub.Unmarshal(cfg))
			assert.Equal(t, tt.expected, cfg)
		})
	}
}

func TestValidateConfig(t *testing.T) {
	tests := []struct {
		name     string
		config   Config
		wantErrs []string
	}{
		{
			name: "valid config",
			config: Config{
				Hostnames:       []string{"_http._tcp.example.com", "_grpc._tcp.example.com"},
				RefreshInterval: 5 * time.Second,
			},
		},
		{
			name: "missing hostnames",
			config: Config{
				RefreshInterval: 5 * time.Second,
			},
			wantErrs: []string{"hostnames must be specified"},
		},
		{
			name: "empty hostname",
			config: Config{
				Hostnames:       []string{"_http._tcp.example.com", ""},
				RefreshInterval: 5 * time.Second,
			},
			wantErrs: []string{"hostnames must not contain empty entries"},
		},
		{
			name: "duplicate hostname",
			config: Config{
				Hostnames:       []string{"_http._tcp.example.com", "_http._tcp.example.com"},
				RefreshInterval: 5 * time.Second,
			},
			wantErrs: []string{`duplicate hostname "_http._tcp.example.com"`},
		},
		{
			name: "invalid refresh interval",
			config: Config{
				Hostnames:       []string{"_http._tcp.example.com"},
				RefreshInterval: 0,
			},
			wantErrs: []string{"refresh_interval must be greater than 0"},
		},
		{
			name:   "multiple errors",
			config: Config{},
			wantErrs: []string{
				"hostnames must be specified",
				"refresh_interval must be greater than 0",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if len(tt.wantErrs) == 0 {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			for _, want := range tt.wantErrs {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}
