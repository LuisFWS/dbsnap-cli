package connection

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

func Parse(raw string) (Connection, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return Connection{}, errors.New("connection URL is invalid")
	}
	driver, ok := ParseDriver(parsed.Scheme)
	if !ok || parsed.Hostname() == "" || strings.Trim(parsed.Path, "/") == "" {
		return Connection{}, errors.New("connection URL must include a supported driver, host, and database")
	}
	connection := Connection{
		Driver:    driver,
		Host:      parsed.Hostname(),
		Port:      parsed.Port(),
		Database:  strings.Trim(parsed.Path, "/"),
		URLParams: parsed.RawQuery,
	}
	if parsed.User != nil {
		connection.Username = parsed.User.Username()
		connection.Password, _ = parsed.User.Password()
	}
	return connection, nil
}

func (connection Connection) Redacted() string {
	host := connection.Host
	if connection.Port != "" {
		host += ":" + connection.Port
	}
	user := ""
	if connection.Username != "" {
		user = connection.Username + "@"
	}
	return fmt.Sprintf("%s://%s%s/%s", connection.Driver, user, host, connection.Database)
}

func ParseDriver(value string) (Driver, bool) {
	switch strings.ToLower(value) {
	case "postgres", "postgresql":
		return DriverPostgres, true
	case "mysql":
		return DriverMySQL, true
	case "mariadb":
		return DriverMariaDB, true
	default:
		return "", false
	}
}

func ParseLaravelDriver(value string) (Driver, bool) {
	if strings.EqualFold(value, "pgsql") {
		return DriverPostgres, true
	}
	return ParseDriver(value)
}
