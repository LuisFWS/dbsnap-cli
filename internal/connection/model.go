package connection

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
