package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadConfig_Auth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("mode = 1\n[auth]\nusername = \"me\"\n"), 0o600))
	t.Setenv("GOCHIVE_CONFIG", path)
	t.Setenv("GOCHIVE_USERNAME", "")
	t.Setenv("GOCHIVE_PASSWORD", "")

	_, err := LoadConfig()
	require.Error(t, err, "a username without a password must not disable auth silently")

	t.Setenv("GOCHIVE_PASSWORD", "secret")
	cfg, err := LoadConfig()
	require.NoError(t, err)
	require.True(t, cfg.Auth.Enabled())
}
