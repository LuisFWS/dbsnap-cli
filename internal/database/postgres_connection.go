package database

import (
	"errors"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

var postgresURLEnvironment = map[string]string{
	"sslmode": "PGSSLMODE", "sslrootcert": "PGSSLROOTCERT",
	"sslcert": "PGSSLCERT", "sslkey": "PGSSLKEY", "sslcrl": "PGSSLCRL",
	"connect_timeout": "PGCONNECT_TIMEOUT",
}

// Keep connection policy out of argv and share it across probes and operations.
func postgresEnvironment(value connection.Connection) ([]string, error) {
	if strings.Contains(value.Database, "=") || strings.HasPrefix(value.Database, "postgres://") || strings.HasPrefix(value.Database, "postgresql://") {
		return nil, errors.New("PostgreSQL database name must not be a connection string")
	}
	parameters, err := url.ParseQuery(value.URLParams)
	if err != nil {
		return nil, errors.New("PostgreSQL URL options are invalid")
	}
	settings := make(map[string]string, len(postgresURLEnvironment)+2)
	for _, name := range postgresURLEnvironment {
		if inherited, exists := os.LookupEnv(name); exists {
			settings[name] = inherited
		}
	}
	for key, values := range parameters {
		name, supported := postgresURLEnvironment[key]
		if !supported || len(values) != 1 || strings.ContainsRune(values[0], 0) {
			return nil, errors.New("PostgreSQL URL contains unsupported or repeated options")
		}
		if key == "sslmode" {
			switch values[0] {
			case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
			default:
				return nil, errors.New("PostgreSQL URL sslmode is invalid")
			}
		}
		settings[name] = values[0]
	}
	if settings["PGSSLROOTCERT"] == "system" {
		if mode := settings["PGSSLMODE"]; mode != "" && mode != "verify-full" {
			return nil, errors.New("PostgreSQL system root certificates require sslmode=verify-full")
		}
		settings["PGSSLMODE"] = "verify-full"
	}
	if value.OriginalHost != "" {
		// libpq connects to hostaddr while checking the certificate against host.
		settings["PGHOSTADDR"] = value.Host
	}
	if value.Password != "" {
		settings["PGPASSWORD"] = value.Password
	}
	names := make([]string, 0, len(settings))
	for name := range settings {
		names = append(names, name)
	}
	sort.Strings(names)
	environment := make([]string, 0, len(names))
	for _, name := range names {
		environment = append(environment, name+"="+settings[name])
	}
	return environment, nil
}
