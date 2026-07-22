package connection

import "strings"

type Driver string

const (
	DriverPostgres Driver = "postgres"
	DriverMySQL    Driver = "mysql"
	DriverMariaDB  Driver = "mariadb"
)

type Connection struct {
	Driver   Driver
	Host     string
	Port     string
	Database string
	Username string
	Password string
}

func (connection Connection) MaskedHost() string {
	host := strings.TrimSpace(connection.Host)
	if len(host) <= 4 {
		return "***"
	}
	runes := []rune(host)
	if len(runes) <= 4 {
		return "***"
	}
	return string(runes[:2]) + "…" + string(runes[len(runes)-2:])
}
