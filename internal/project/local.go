package project

import (
	"errors"
	"fmt"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

func ResolveLocal(context Context, override config.Local) (connection.Connection, error) {
	if override.Resolver != "" && override.Resolver != "auto" {
		return connection.Connection{}, fmt.Errorf("local resolver %q is not supported", override.Resolver)
	}
	if override.URLVar != "" {
		if value := context.Env[override.URLVar]; value != "" {
			return connection.Parse(value)
		}
		return connection.Connection{}, fmt.Errorf("local database URL variable %s is not set", override.URLVar)
	}
	switch context.Framework {
	case FrameworkLaravel:
		return resolveLaravel(context.Env, override)
	case FrameworkPrisma:
		if value := context.Env["DATABASE_URL"]; value != "" {
			return connection.Parse(value)
		}
	case FrameworkUnknown:
		if value := context.Env["DATABASE_URL"]; value != "" {
			return connection.Parse(value)
		}
		if context.Env["DB_CONNECTION"] != "" {
			return resolveLaravel(context.Env, override)
		}
	}
	return connection.Connection{}, errors.New("local database connection could not be resolved; declare it in .dbsync.yml or configure the project .env")
}

func resolveLaravel(env map[string]string, override config.Local) (connection.Connection, error) {
	driverValue := env["DB_CONNECTION"]
	if override.DriverVar != "" && env[override.DriverVar] != "" {
		driverValue = env[override.DriverVar]
	}
	driver, ok := connection.ParseLaravelDriver(driverValue)
	if !ok {
		return connection.Connection{}, errors.New("Laravel DB_CONNECTION is not supported")
	}
	if env["DB_HOST"] == "" || env["DB_DATABASE"] == "" {
		return connection.Connection{}, errors.New("Laravel local database requires DB_HOST and DB_DATABASE")
	}
	return connection.Connection{
		Driver: driver, Host: env["DB_HOST"], Port: env["DB_PORT"], Database: env["DB_DATABASE"],
		Username: env["DB_USERNAME"], Password: env["DB_PASSWORD"],
	}, nil
}
