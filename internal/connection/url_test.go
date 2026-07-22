package connection

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactedURLOmitsPassword(t *testing.T) {
	connection, err := Parse("postgres://user:secret@host/app")

	require.NoError(t, err)
	require.NotContains(t, connection.Redacted(), "secret")
	require.Contains(t, connection.Redacted(), "host")
	require.Equal(t, DriverPostgres, connection.Driver)
}

func TestMaskedHostOmitsFullHostname(t *testing.T) {
	value := Connection{Host: "database.example.com"}.MaskedHost()

	require.NotContains(t, value, "database.example.com")
	require.Contains(t, value, "…")
}
