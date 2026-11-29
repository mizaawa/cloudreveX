package conf

import (
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

func TestIniProvider(t *testing.T) {
	logger := logging.NewConsoleLogger(logging.LevelError)
	path := filepath.Join(t.TempDir(), "nested", "conf.ini")
	defaults, err := NewIniConfigProvider(path, logger)
	require.NoError(t, err)
	require.FileExists(t, path)
	require.Equal(t, MasterMode, defaults.System().Mode)
	require.NoError(t, os.WriteFile(path, []byte("[Database]\nPassword233root\n"), 0600))
	_, err = NewIniConfigProvider(path, logger)
	require.Error(t, err)
	require.NoError(t, os.WriteFile(path, []byte("[System]\nMode=invalid\n"), 0600))
	_, err = NewIniConfigProvider(path, logger)
	require.Error(t, err)
	require.NoError(t, os.WriteFile(path, []byte("[System]\nListen=127.0.0.1:3000\n[Database]\nType=mysql\nName=example\n"), 0600))
	cfg, err := NewIniConfigProvider(path, logger)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:3000", cfg.System().Listen)
	require.Equal(t, MySqlDB, cfg.Database().Type)
	require.Equal(t, "example", cfg.Database().Name)
}
