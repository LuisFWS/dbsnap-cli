package database

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

type MySQLClient struct {
	Runner   Runner
	LookPath func(string) (string, error)
}

func (client MySQLClient) Ping(ctx context.Context, value connection.Connection) error {
	if value.Driver != connection.DriverMySQL && value.Driver != connection.DriverMariaDB {
		return errors.New("MySQL client received an incompatible connection")
	}
	name, err := client.findFirst("mariadb", "mysql")
	if err != nil {
		return errors.New("neither mariadb nor mysql is installed")
	}
	args := append(appendMySQLConnectionArgs(nil, value), "--connect-timeout=5", "--execute=DO 1", value.Database)
	return client.Runner.Run(ctx, name, args, passwordEnv("MYSQL_PWD", value.Password), nil)
}

func (client MySQLClient) Dump(ctx context.Context, source connection.Connection, file string) error {
	if source.Driver != connection.DriverMySQL && source.Driver != connection.DriverMariaDB {
		return errors.New("MySQL client received an incompatible connection")
	}
	name, err := client.findFirst("mariadb-dump", "mysqldump")
	if err != nil {
		return errors.New("neither mariadb-dump nor mysqldump is installed")
	}
	return client.Runner.Run(ctx, name, MySQLDumpArgs(source, file), passwordEnv("MYSQL_PWD", source.Password), nil)
}

func (client MySQLClient) Restore(ctx context.Context, destination connection.Connection, file string, _ RestoreOptions) error {
	if destination.Driver != connection.DriverMySQL && destination.Driver != connection.DriverMariaDB {
		return errors.New("MySQL client received an incompatible connection")
	}
	name, err := client.findFirst("mariadb", "mysql")
	if err != nil {
		return errors.New("neither mariadb nor mysql is installed")
	}
	input, err := os.Open(file)
	if err != nil {
		return errors.New("could not open the SQL snapshot")
	}
	defer input.Close()
	if err := client.Runner.Run(ctx, name, MySQLResetArgs(destination), passwordEnv("MYSQL_PWD", destination.Password), nil); err != nil {
		return err
	}
	return client.Runner.Run(ctx, name, MySQLRestoreArgs(destination), passwordEnv("MYSQL_PWD", destination.Password), input)
}

func MySQLDumpArgs(source connection.Connection, file string) []string {
	// Tablespaces need the PROCESS privilege, which application users lack.
	args := []string{"--routines", "--events", "--triggers", "--single-transaction", "--no-tablespaces"}
	args = appendMySQLConnectionArgs(args, source)
	return append(args, "--result-file="+file, source.Database)
}

func MySQLRestoreArgs(destination connection.Connection) []string {
	return append(appendMySQLConnectionArgs(nil, destination), destination.Database)
}

func MySQLResetArgs(destination connection.Connection) []string {
	identifier := "`" + strings.ReplaceAll(destination.Database, "`", "``") + "`"
	statement := "DROP DATABASE IF EXISTS " + identifier + "; CREATE DATABASE " + identifier + ";"
	return append(appendMySQLConnectionArgs(nil, destination), "--execute="+statement)
}

func appendMySQLConnectionArgs(args []string, value connection.Connection) []string {
	args = append(args, "--host="+value.Host)
	if value.Port != "" {
		args = append(args, "--port="+value.Port)
	}
	if value.Username != "" {
		args = append(args, "--user="+value.Username)
	}
	return args
}

func (client MySQLClient) findFirst(names ...string) (string, error) {
	lookup := client.LookPath
	if lookup == nil {
		return "", errors.New("database client lookup is unavailable")
	}
	for _, name := range names {
		if _, err := lookup(name); err == nil {
			return name, nil
		}
	}
	return "", errors.New("database client is not installed")
}
