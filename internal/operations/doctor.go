package operations

type BinaryLookup func(string) (string, error)

type DoctorReport struct {
	PostgresReady    bool
	MySQLReady       bool
	OnePasswordReady bool
	Missing          []string
}

func Doctor(lookup BinaryLookup) DoctorReport {
	report := DoctorReport{}
	pgDump := found(lookup, "pg_dump")
	pgRestore := found(lookup, "pg_restore")
	psql := found(lookup, "psql")
	report.PostgresReady = pgDump && pgRestore && psql
	if !pgDump {
		report.Missing = append(report.Missing, "pg_dump")
	}
	if !pgRestore {
		report.Missing = append(report.Missing, "pg_restore")
	}
	if !psql {
		report.Missing = append(report.Missing, "psql")
	}

	dump := found(lookup, "mariadb-dump") || found(lookup, "mysqldump")
	restore := found(lookup, "mariadb") || found(lookup, "mysql")
	report.MySQLReady = dump && restore
	if !dump {
		report.Missing = append(report.Missing, "mariadb-dump/mysqldump")
	}
	if !restore {
		report.Missing = append(report.Missing, "mariadb/mysql")
	}
	report.OnePasswordReady = found(lookup, "op")
	if !report.OnePasswordReady {
		report.Missing = append(report.Missing, "op")
	}
	return report
}

func found(lookup BinaryLookup, name string) bool {
	if lookup == nil {
		return false
	}
	_, err := lookup(name)
	return err == nil
}
