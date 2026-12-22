// Package store reads the local Horasphere database (read-only) through the MySQL container.
package store

import (
	"fmt"
	"strings"

	"pulsar-dev-tool/internal/docker"
)

// Row is one result row keyed by column name. SQL NULL columns are absent.
type Row map[string]string

// Store runs a read-only SQL query.
type Store interface {
	Query(sql string) ([]Row, error)
}

// MySQL runs queries with the mysql client inside the DB container (the root password never leaves it).
type MySQL struct {
	Docker    docker.Runner
	Container string
	Database  string
}

func (m MySQL) Query(sql string) ([]Row, error) {
	stdout, stderr, err := m.Docker.Run(sql, "exec", "-i", m.Container, "sh", "-c",
		`mysql -uroot -p"$MYSQL_ROOT_PASSWORD" --init-command="SET SESSION TRANSACTION READ ONLY" --default-character-set=utf8mb4 -B "$1"`,
		"sh", m.Database)
	if err != nil {
		return nil, fmt.Errorf("sql: %w: %s", err, errorText(stderr, stdout))
	}
	return parseBatch(stdout), nil
}

// errorText drops mysql's password warning and falls back to stdout when stderr is empty.
func errorText(stderr, stdout string) string {
	var lines []string
	for _, l := range strings.Split(stderr, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "Using a password") {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return strings.TrimSpace(stdout)
	}
	return strings.Join(lines, "\n")
}

// parseBatch parses the tab-separated output of mysql -B (header line first).
func parseBatch(out string) []Row {
	out = strings.TrimRight(out, "\n")
	if out == "" {
		return nil
	}
	lines := strings.Split(out, "\n")
	header := strings.Split(lines[0], "\t")
	var rows []Row
	for _, line := range lines[1:] {
		cols := strings.Split(line, "\t")
		r := Row{}
		for i, h := range header {
			if i < len(cols) && cols[i] != "NULL" {
				r[h] = unescape(cols[i])
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// unescape reverses the escaping mysql -B applies to tabs, newlines and backslashes.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i == len(s)-1 {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case '0':
			b.WriteByte(0)
		case '\\':
			b.WriteByte('\\')
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// Lit quotes a value as a SQL string literal, escaping backslashes and quotes.
func Lit(v string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `''`, "\x00", `\0`).Replace(v) + "'"
}

// One returns the first row of the query, or nil when there is none.
func One(s Store, sql string) (Row, error) {
	rows, err := s.Query(sql)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}
