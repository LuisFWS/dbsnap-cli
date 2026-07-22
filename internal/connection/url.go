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
	driver, ok := normalizeDriver(parsed.Scheme)
	if !ok || parsed.Hostname() == "" || strings.Trim(parsed.Path, "/") == "" {
		return Connection{}, errors.New("connection URL must include a supported driver, host, and database")
	}
	connection := Connection{
		Driver:   driver,
		Host:     parsed.Hostname(),
		Port:     parsed.Port(),
		Database: strings.Trim(parsed.Path, "/"),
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

func normalizeDriver(value string) (string, bool) {
	switch strings.ToLower(value) {
	case "postgres", "postgresql":
		return "postgres", true
	case "mysql":
		return "mysql", true
	case "mariadb":
		return "mariadb", true
	default:
		return "", false
	}
}
