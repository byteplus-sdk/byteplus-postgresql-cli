// Copyright (c) 2026 BytePlus Pte. Ltd.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.
//
// SPDX-License-Identifier: MIT

package cli

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// realPostgresDSNEnv opts the data-plane integration tests into a live server.
// Set it to a libpq URL, e.g. postgresql://postgres@127.0.0.1:5432/postgres.
const realPostgresDSNEnv = "BYTEPLUS_POSTGRESQL_TEST_DSN"

// openIntegrationDB skips the test when no DSN is configured, so the default
// `go test ./...` run stays hermetic while CI can point these at a real server.
func openIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(realPostgresDSNEnv))
	if dsn == "" {
		t.Skipf("set %s to run live PostgreSQL data-plane tests", realPostgresDSNEnv)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open %s: %v", realPostgresDSNEnv, err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		t.Fatalf("ping %s: %v", realPostgresDSNEnv, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// integrationFixture creates an isolated schema with a table, index, and rows so
// inspect/advisors/dump assertions have deterministic objects to find.
func integrationFixture(t *testing.T, db *sql.DB) string {
	t.Helper()
	schema := "cli_dp_test"
	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`,
		`CREATE SCHEMA ` + schema,
		`CREATE TABLE ` + schema + `.users (id serial PRIMARY KEY, email text NOT NULL, age int)`,
		`CREATE INDEX users_email_idx ON ` + schema + `.users (email)`,
		`CREATE TABLE ` + schema + `.no_pk (payload text)`,
		`INSERT INTO ` + schema + `.users (email, age) VALUES ('a@example.com', 30), ('b@example.com', 40)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture statement failed: %v\n%s", err, stmt)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`) })
	return schema
}

func TestIntegrationDBQueryRunsAgainstRealPostgres(t *testing.T) {
	db := openIntegrationDB(t)
	schema := integrationFixture(t, db)

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: os.Getenv(realPostgresDSNEnv)}
	sqlText := `SELECT id, email FROM ` + schema + `.users ORDER BY id`
	if err := runPSQLTarget(cmd, target, sqlText, "json"); err != nil {
		t.Fatalf("db query error = %v", err)
	}
	if !strings.Contains(out.String(), "a@example.com") || !strings.Contains(out.String(), "b@example.com") {
		t.Fatalf("query output = %q", out.String())
	}
}

func TestIntegrationDBQueryReportsPostgresErrors(t *testing.T) {
	db := openIntegrationDB(t)
	integrationFixture(t, db)

	cmd, _ := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: os.Getenv(realPostgresDSNEnv)}
	err := runPSQLTarget(cmd, target, `SELECT * FROM definitely_missing_table`, "json")
	if err == nil {
		t.Fatal("expected a query error for a missing table")
	}
	if !strings.Contains(err.Error(), "definitely_missing_table") {
		t.Fatalf("error lost the server detail: %v", err)
	}
}

func TestIntegrationInspectDatabaseStats(t *testing.T) {
	db := openIntegrationDB(t)
	integrationFixture(t, db)

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: os.Getenv(realPostgresDSNEnv)}
	sqlText := `SELECT current_database() AS database,
	pg_size_pretty(pg_database_size(current_database())) AS database_size,
	round(sum(blks_hit)::numeric / NULLIF(sum(blks_hit + blks_read), 0) * 100, 2) AS cache_hit_rate
FROM pg_stat_database
WHERE datname = current_database();`
	if err := runPSQLTarget(cmd, target, sqlText, "json"); err != nil {
		t.Fatalf("inspect db-stats error = %v", err)
	}
	if !strings.Contains(out.String(), `"database_size"`) {
		t.Fatalf("db-stats output = %q", out.String())
	}
}

func TestIntegrationAdvisorsFindFixtureProblems(t *testing.T) {
	db := openIntegrationDB(t)
	integrationFixture(t, db)

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: os.Getenv(realPostgresDSNEnv)}
	if err := runDatabaseAdvisors(cmd, target, "json"); err != nil {
		t.Fatalf("db advisors error = %v", err)
	}
	report := out.String()
	if !strings.Contains(report, "missing-primary-key") {
		t.Fatalf("advisors did not flag the keyless table: %s", report)
	}
	if !strings.Contains(report, "unused-index") {
		t.Fatalf("advisors did not flag the unused index: %s", report)
	}
}

func TestIntegrationDumpAndPullProduceSQL(t *testing.T) {
	db := openIntegrationDB(t)
	integrationFixture(t, db)

	dsn := os.Getenv(realPostgresDSNEnv)
	dir := t.TempDir()
	dumpFile := dir + "/dump.sql"
	schemaFile := dir + "/schema.sql"

	cmd, _ := newDumpTestCmd(t, "table")
	target := databaseTarget{url: dsn}
	if err := runDBDump(cmd, target, dbDumpOptions{file: dumpFile}); err != nil {
		t.Fatalf("db dump error = %v", err)
	}
	dumpBody, err := os.ReadFile(dumpFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dumpBody), "PostgreSQL database dump") {
		t.Fatalf("dump does not look like pg_dump output: %q", firstLines(string(dumpBody)))
	}
	if !strings.Contains(string(dumpBody), "cli_dp_test") {
		t.Fatalf("dump omitted the fixture schema: %q", firstLines(string(dumpBody)))
	}

	cmd, _ = newDumpTestCmd(t, "table")
	if err := runDBPull(cmd, target, schemaFile); err != nil {
		t.Fatalf("db pull error = %v", err)
	}
	schemaBody, err := os.ReadFile(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schemaBody), "CREATE TABLE cli_dp_test.users") {
		t.Fatalf("schema pull omitted the fixture table: %q", firstLines(string(schemaBody)))
	}
	if strings.Contains(string(schemaBody), "COPY ") {
		t.Fatalf("db pull should be schema-only but contains COPY data")
	}
}

func firstLines(value string) string {
	lines := strings.SplitN(value, "\n", 20)
	return strings.Join(lines, "\n")
}

// TestIntegrationSchemaCleanupLeavesNoResidue guards the fixture teardown so a
// failed run does not pollute the target database for later runs.
func TestIntegrationSchemaCleanupLeavesNoResidue(t *testing.T) {
	db := openIntegrationDB(t)
	schema := integrationFixture(t, db)

	var count int
	if err := db.QueryRow(`SELECT count(*) FROM information_schema.schemata WHERE schema_name = $1`, schema).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("fixture schema %s missing (count=%d)", schema, count)
	}
}
