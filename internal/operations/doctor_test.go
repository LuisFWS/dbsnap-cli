package operations

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDoctorAcceptsMariaDBToolchain(t *testing.T) {
	report := Doctor(func(name string) (string, error) {
		switch name {
		case "pg_dump", "pg_restore", "psql", "mariadb-dump", "mariadb", "op":
			return "/usr/local/bin/" + name, nil
		default:
			return "", errors.New("missing")
		}
	})

	require.True(t, report.PostgresReady)
	require.True(t, report.MySQLReady)
	require.True(t, report.OnePasswordReady)
}
