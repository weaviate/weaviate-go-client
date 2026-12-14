package weaviate

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The test binary's main module is this one, so its path must match the
// path Version looks up among a user binary's dependencies.
func TestModulePath(t *testing.T) {
	info, ok := debug.ReadBuildInfo()
	require.True(t, ok, "build info")
	assert.Equal(t, info.Main.Path, modulePath, "module path")
	assert.Equal(t, develVersion, Version(), "version in own tests")
}

func TestVersionFrom(t *testing.T) {
	const released = "v6.1.0"
	for _, tt := range []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{
			name: "released dependency",
			info: &debug.BuildInfo{Deps: []*debug.Module{
				{Path: "github.com/stretchr/testify", Version: "v1.9.0"},
				{Path: modulePath, Version: released},
			}},
			ok:   true,
			want: released,
		},
		{
			name: "replaced dependency",
			info: &debug.BuildInfo{Deps: []*debug.Module{
				{Path: modulePath, Version: released, Replace: &debug.Module{Path: "../weaviate-go-client"}},
			}},
			ok:   true,
			want: develVersion,
		},
		{
			name: "other major version",
			info: &debug.BuildInfo{Deps: []*debug.Module{
				{Path: "github.com/weaviate/weaviate-go-client/v5", Version: "v5.6.0"},
			}},
			ok:   true,
			want: develVersion,
		},
		{
			name: "no build info",
			want: develVersion,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, versionFrom(tt.info, tt.ok))
		})
	}
}
