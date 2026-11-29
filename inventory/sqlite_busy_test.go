package inventory

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSQLiteBusyTimeoutOnEveryConnection(t *testing.T) {
	for _, tc := range []struct {
		name, driver, query string
		milliseconds        int
	}{
		{"database file", "sqlite3", "", 5000},
		{"explicit database URL", "sqlite", "?mode=rwc", 5000},
		{"operator override", "sqlite", "?mode=rwc&_pragma=busy_timeout(250)", 250},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "acl.db")
			if tc.query != "" {
				dsn = "file:" + filepath.ToSlash(dsn) + tc.query
			}
			db, err := sql.Open(tc.driver, sqliteDSN(dsn))
			require.NoError(t, err)
			defer db.Close()
			for i := 0; i < 2; i++ {
				conn, err := db.Conn(context.Background())
				require.NoError(t, err)
				defer conn.Close() // Keep the first checked out to exercise a second connection.
				var value int
				require.NoError(t, conn.QueryRowContext(context.Background(), "PRAGMA busy_timeout").Scan(&value))
				require.Equal(t, tc.milliseconds, value)
			}
		})
	}
}
