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
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/spf13/cobra"
)

// stubOpenPostgresDB routes the data-plane commands at a sqlmock handle so the
// real query, result-collection, formatting, and advisors code paths run without
// a live PostgreSQL server.
func stubOpenPostgresDB(t *testing.T, db *sql.DB) {
	t.Helper()
	previous := openPostgresDB
	openPostgresDB = func(driverName, dataSourceName string) (*sql.DB, error) {
		return db, nil
	}
	t.Cleanup(func() { openPostgresDB = previous })
}

// newSQLMock builds a sqlmock handle with ping monitoring enabled, because the
// data-plane commands always Ping before querying.
func newSQLMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	stubOpenPostgresDB(t, db)
	return db, mock
}

// newSQLMockEqual is newSQLMock with exact query matching, needed by the
// advisors tests which assert on every check query.
func newSQLMockEqual(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true),
		sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	stubOpenPostgresDB(t, db)
	return db, mock
}

func newDataPlaneTestCmd(t *testing.T, format string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetContext(withGlobals(context.Background(), &Globals{Output: format}))
	return cmd, &out
}

func stubCollectPostgresQueryResults(t *testing.T, results []sqlResult, err error) {
	t.Helper()
	previous := collectPostgresQueryResults
	collectPostgresQueryResults = func(context.Context, string, string) ([]sqlResult, error) {
		return results, err
	}
	t.Cleanup(func() { collectPostgresQueryResults = previous })
}

func TestRunPSQLTargetExecutesQueryAndFormatsResult(t *testing.T) {
	stubCollectPostgresQueryResults(t, []sqlResult{{
		columns: []string{"version", "current_database"},
		values:  [][]any{{"PostgreSQL 17.5", "aidb"}},
	}}, nil)

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runPSQLTarget(cmd, target, "SELECT version()", "json"); err != nil {
		t.Fatalf("runPSQLTarget() error = %v", err)
	}

	var rows []map[string]any
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if len(rows) != 1 || rows[0]["version"] != "PostgreSQL 17.5" || rows[0]["current_database"] != "aidb" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestRunPSQLTargetKeepsMultipleQueryResults(t *testing.T) {
	stubCollectPostgresQueryResults(t, []sqlResult{
		{columns: []string{"first_result"}, values: [][]any{{int64(1)}}},
		{columns: []string{"second_result"}, values: [][]any{{int64(2)}}},
	}, nil)

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runPSQLTarget(cmd, target, "SELECT 1 AS first_result; SELECT 2 AS second_result;", "json"); err != nil {
		t.Fatalf("runPSQLTarget() error = %v", err)
	}
	if !strings.Contains(out.String(), `"first_result"`) || !strings.Contains(out.String(), `"second_result"`) {
		t.Fatalf("multiple query results were not preserved: %q", out.String())
	}
}

func TestRunPSQLTargetRendersTableAndUnaligned(t *testing.T) {
	for _, format := range []string{"table", "unaligned", "csv", "tsv", "yaml"} {
		t.Run(format, func(t *testing.T) {
			stubCollectPostgresQueryResults(t, []sqlResult{{
				columns: []string{"id", "name"},
				values:  [][]any{{int64(1), "alice"}},
			}}, nil)

			cmd, out := newDataPlaneTestCmd(t, format)
			target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
			if err := runPSQLTarget(cmd, target, "SELECT id, name FROM users", format); err != nil {
				t.Fatalf("runPSQLTarget(%s) error = %v", format, err)
			}
			if out.Len() == 0 {
				t.Fatalf("format %s produced no output", format)
			}
			if !strings.Contains(out.String(), "alice") {
				t.Fatalf("format %s lost row data: %q", format, out.String())
			}
		})
	}
}

func TestRunPSQLTargetTranslatesMissingPgStatStatements(t *testing.T) {
	stubCollectPostgresQueryResults(t, nil, &pgconn.PgError{
		Code:    "42P01",
		Message: `relation "pg_stat_statements" does not exist`,
	})

	cmd, _ := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	err := runPSQLTarget(cmd, target, "SELECT query FROM pg_stat_statements", "json")
	if err == nil {
		t.Fatal("expected a query error")
	}
	if !strings.Contains(err.Error(), "pg_stat_statements 扩展未启用") {
		t.Fatalf("error was not translated: %v", err)
	}
}

func TestRunPSQLTargetReportsConnectionFailure(t *testing.T) {
	stubCollectPostgresQueryResults(t, nil, fmt.Errorf("connect to PostgreSQL: %w", sql.ErrConnDone))

	cmd, _ := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	err := runPSQLTarget(cmd, target, "SELECT 1", "json")
	if err == nil || !strings.Contains(err.Error(), "connect to PostgreSQL") {
		t.Fatalf("error = %v, want a connection error", err)
	}
}

func TestRunPSQLTargetRejectsMissingTarget(t *testing.T) {
	cmd, _ := newDataPlaneTestCmd(t, "json")
	err := runPSQLTarget(cmd, databaseTarget{}, "SELECT 1", "json")
	if err == nil || !strings.Contains(err.Error(), "no database target selected") {
		t.Fatalf("error = %v, want a target selection error", err)
	}
}

func TestInspectDatabaseQueriesRunAgainstDataPlane(t *testing.T) {
	_, mock := newSQLMock(t)

	mock.ExpectPing()
	mock.ExpectQuery("pg_stat_database").
		WillReturnRows(sqlmock.NewRows([]string{"database", "database_size", "cache_hit_rate"}).
			AddRow("aidb", "7392 kB", "93.94"))

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	sqlText := `SELECT current_database() AS database,
	pg_size_pretty(pg_database_size(current_database())) AS database_size,
	round(sum(blks_hit)::numeric / NULLIF(sum(blks_hit + blks_read), 0) * 100, 2) AS cache_hit_rate
FROM pg_stat_database
WHERE datname = current_database();`
	if err := runPSQLTarget(cmd, target, sqlText, "json"); err != nil {
		t.Fatalf("db-stats error = %v", err)
	}
	if !strings.Contains(out.String(), `"cache_hit_rate": "93.94"`) {
		t.Fatalf("db-stats output = %q", out.String())
	}
}

func TestRunDatabaseAdvisorsBuildsReportFromChecks(t *testing.T) {
	_, mock := newSQLMockEqual(t)

	mock.ExpectPing()
	for _, check := range advisorChecks {
		if check.Optional {
			continue
		}
		rows := sqlmock.NewRows([]string{"severity", "category", "object", "message", "remediation"})
		switch check.Category {
		case "unused-index":
			rows.AddRow("info", "unused-index", "public.users_pkey",
				"Index has not been scanned since statistics reset (idx_scan=0).",
				"Review the index before removing it.")
		case "dead-tuples":
			rows.AddRow("warning", "dead-tuples", "public.events",
				"Table has 5000 dead tuples.", "Run VACUUM (ANALYZE) on the table.")
		}
		mock.ExpectQuery(check.Query).WillReturnRows(rows)
	}
	mock.ExpectQuery(advisorChecks[len(advisorChecks)-1].Query).
		WillReturnError(&pgconn.PgError{
			Code:    "42P01",
			Message: `relation "pg_stat_statements" does not exist`,
		})

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runDatabaseAdvisors(cmd, target, "json"); err != nil {
		t.Fatalf("runDatabaseAdvisors() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}

	var report advisorReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("advisors output is not JSON: %v\n%s", err, out.String())
	}
	if report.Summary.Info != 1 || report.Summary.Warning != 1 || report.Summary.Skipped != 1 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
	var skipped advisorFinding
	for _, finding := range report.Findings {
		if finding.Severity == "skipped" {
			skipped = finding
		}
	}
	if skipped.Category != "slow-query" || !strings.Contains(skipped.Message, "pg_stat_statements") {
		t.Fatalf("slow-query was not reported as skipped: %+v", skipped)
	}
}

func TestRunDatabaseAdvisorsReportsNonOptionalFailures(t *testing.T) {
	_, mock := newSQLMockEqual(t)

	mock.ExpectPing()
	for _, check := range advisorChecks {
		if check.Category == "unused-index" {
			mock.ExpectQuery(check.Query).WillReturnError(&pgconn.PgError{Code: "42501", Message: "permission denied"})
			continue
		}
		mock.ExpectQuery(check.Query).
			WillReturnRows(sqlmock.NewRows([]string{"severity", "category", "object", "message", "remediation"}))
	}

	cmd, out := newDataPlaneTestCmd(t, "json")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runDatabaseAdvisors(cmd, target, "json"); err != nil {
		t.Fatalf("runDatabaseAdvisors() error = %v", err)
	}

	var report advisorReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("advisors output is not JSON: %v\n%s", err, out.String())
	}
	if report.Summary.Skipped != 1 {
		t.Fatalf("expected one skipped check, got %+v", report.Summary)
	}
	for _, finding := range report.Findings {
		if finding.Category == "unused-index" && !strings.Contains(finding.Message, "permission denied") {
			t.Fatalf("skipped message lost the failure detail: %+v", finding)
		}
	}
}

func TestRunDatabaseAdvisorsUnalignedOutput(t *testing.T) {
	_, mock := newSQLMockEqual(t)

	mock.ExpectPing()
	for _, check := range advisorChecks {
		mock.ExpectQuery(check.Query).
			WillReturnRows(sqlmock.NewRows([]string{"severity", "category", "object", "message", "remediation"}))
	}

	cmd, out := newDataPlaneTestCmd(t, "unaligned")
	target := databaseTarget{url: "postgresql://user:pass@host:5432/aidb"}
	if err := runDatabaseAdvisors(cmd, target, "unaligned"); err != nil {
		t.Fatalf("runDatabaseAdvisors() error = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("clean database should produce no unaligned findings, got %q", out.String())
	}
}
