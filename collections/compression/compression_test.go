package compression_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6/collections/compression"
	"github.com/weaviate/weaviate-go-client/v6/internal"
)

// TestCompression ensures that all modules are registered with [compression.Registry]
// and that they produce correct configurations when serialized.
func TestCompression(t *testing.T) {
	for _, tt := range []struct {
		name   compression.Type                  // Module name.
		module internal.Module[compression.Type] // Compression configuration.
		conf   map[string]any                    // Expected configuration.
	}{
		{
			name: "rq",
			module: compression.RQ{
				Bits:          1,
				RescoreLimit:  2,
				RescoreFactor: 3.14,
				Cache:         true,
				Centering:     true,
			},
			conf: map[string]any{
				"bits":          1,
				"rescoreLimit":  2,
				"rescoreFactor": 3.14,
				"cache":         true,
				"centering":     true,
			},
		},
		{
			name:   "rq default",
			module: compression.RQ{},
			conf:   make(map[string]any),
		},
		{
			name: "bq",
			module: compression.BQ{
				RescoreLimit:  1,
				RescoreFactor: 3.14,
				Cache:         true,
			},
			conf: map[string]any{
				"rescoreLimit":  1,
				"rescoreFactor": 3.14,
				"cache":         true,
			},
		},
		{
			name:   "bq default",
			module: compression.BQ{},
			conf:   make(map[string]any),
		},
		{
			name: "pq",
			module: compression.PQ{
				Centroids:     1,
				Segments:      2,
				TrainingLimit: 3,
				RescoreLimit:  4,
				RescoreFactor: 3.14,
				Encoder: compression.PQEncoder{
					Type:         compression.PQEncoderTypeKmeans,
					Distribution: compression.PQDistributionLogNormal,
				},
				BitCompression: true,
			},
			conf: map[string]any{
				"centroids":      1,
				"segments":       2,
				"trainingLimit":  3,
				"rescoreLimit":   4,
				"rescoreFactor":  3.14,
				"bitCompression": true,
				"encoder": map[string]any{
					"type":         compression.PQEncoderTypeKmeans,
					"distribution": compression.PQDistributionLogNormal,
				},
			},
		},
		{
			name:   "pq default",
			module: compression.PQ{},
			conf:   make(map[string]any),
		},
		{
			name: "sq",
			module: compression.SQ{
				TrainingLimit: 1,
				RescoreLimit:  2,
				RescoreFactor: 3.14,
				Cache:         true,
			},
			conf: map[string]any{
				"trainingLimit": 1,
				"rescoreLimit":  2,
				"rescoreFactor": 3.14,
				"cache":         true,
			},
		},
		{
			name:   "sq default",
			module: compression.SQ{},
			conf:   make(map[string]any),
		},
	} {
		t.Run(string(tt.name), func(t *testing.T) {
			name := strings.Split(string(tt.name), " ")[0]
			assert.EqualValues(t, name, tt.module.Name(), "module name")

			conf, err := compression.Registry.Encode(tt.module)
			require.NoError(t, err, "encode")
			assert.Equal(t, tt.conf, conf, "encoded configuration")

			module, err := compression.Registry.Decode(name, conf)
			require.NoError(t, err, "decode")
			assert.EqualExportedValues(t, tt.module, module, "decoded module")
		})
	}
}
