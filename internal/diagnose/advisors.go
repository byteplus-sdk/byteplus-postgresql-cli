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

// Package diagnose holds the read-only PostgreSQL health checks shared by the
// CLI (db advisors, inspect db) and the MCP server. Keeping the SQL here means
// both surfaces run exactly the same queries.
package diagnose

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// Finding is one actionable result from an advisor check.
type Finding struct {
	Severity    string `json:"severity" yaml:"severity"`
	Category    string `json:"category" yaml:"category"`
	Object      string `json:"object,omitempty" yaml:"object,omitempty"`
	Message     string `json:"message" yaml:"message"`
	Remediation string `json:"remediation,omitempty" yaml:"remediation,omitempty"`
}

// Summary counts findings by severity.
type Summary struct {
	Critical int `json:"critical" yaml:"critical"`
	Warning  int `json:"warning" yaml:"warning"`
	Info     int `json:"info" yaml:"info"`
	Skipped  int `json:"skipped" yaml:"skipped"`
}

// Report is the full advisor result.
type Report struct {
	Summary  Summary   `json:"summary" yaml:"summary"`
	Findings []Finding `json:"findings" yaml:"findings"`
}

// Check is one advisor query. Optional checks are reported as skipped when the
// required extension is absent rather than failing the whole run.
type Check struct {
	Category string
	Query    string
	Optional bool
}

// AdvisorChecks is the ordered set of health checks run by `db advisors`.
var AdvisorChecks = []Check{
	{
		Category: "dead-tuples",
		Query: `SELECT 'warning', 'dead-tuples', schemaname || '.' || relname,
	format('Table has %s dead tuples.', n_dead_tup),
		'Run VACUUM (ANALYZE) on the table.'
FROM pg_stat_user_tables
WHERE n_dead_tup > 0 AND n_dead_tup > GREATEST(n_live_tup, 1000) * 0.2
ORDER BY n_dead_tup DESC;`,
	},
	{
		Category: "missing-primary-key",
		Query: `SELECT 'warning', 'missing-primary-key', n.nspname || '.' || c.relname,
	'Table has no primary key.',
	'Add a primary key if the table is used for application data or replication.'
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind = 'r' AND n.nspname NOT IN ('pg_catalog', 'information_schema')
	AND NOT EXISTS (
		SELECT 1 FROM pg_constraint con
		WHERE con.conrelid = c.oid AND con.contype = 'p'
	)
ORDER BY 3;`,
	},
	{
		Category: "unused-index",
		Query: `SELECT 'info', 'unused-index', schemaname || '.' || indexrelname,
	format('Index has not been scanned since statistics reset (idx_scan=%s).', idx_scan),
	'Review the index before removing it; zero scans do not prove that it is safe to drop.'
FROM pg_stat_user_indexes
WHERE idx_scan = 0
ORDER BY 3;`,
	},
	{
		Category: "long-transaction",
		Query: `SELECT 'warning', 'long-transaction', pid::text,
	format('Transaction has been open for %s.', now() - xact_start),
	'Commit or roll back the transaction; investigate sessions that remain open.'
FROM pg_stat_activity
WHERE xact_start IS NOT NULL AND now() - xact_start > interval '5 minutes'
ORDER BY xact_start;`,
	},
	{
		Category: "slow-query",
		Optional: true,
		Query: `SELECT 'warning', 'slow-query', left(query, 120),
	format('Query mean execution time is %s ms across %s calls.', round(mean_exec_time::numeric, 2), calls),
	'Inspect the query plan and consider indexes or query changes.'
FROM pg_stat_statements
WHERE calls > 0
ORDER BY mean_exec_time DESC
LIMIT 20;`,
	},
}

// RunAdvisors executes every check against db and assembles a Report. Checks that
// fail are reported as skipped findings rather than aborting the run.
func RunAdvisors(ctx context.Context, db *sql.DB) Report {
	report := Report{}
	for _, check := range AdvisorChecks {
		findings, err := runCheck(ctx, db, check)
		if err != nil {
			if check.Optional && IsMissingPgStatStatements(err) {
				report.Findings = append(report.Findings, Finding{
					Severity: "skipped", Category: check.Category,
					Message:     "pg_stat_statements is not enabled; slow-query check was skipped.",
					Remediation: "Ask a DBA to enable pg_stat_statements, then rerun the check.",
				})
				continue
			}
			report.Findings = append(report.Findings, Finding{
				Severity: "skipped", Category: check.Category,
				Message: "Check was skipped: " + err.Error(),
			})
			continue
		}
		report.Findings = append(report.Findings, findings...)
	}
	for _, finding := range report.Findings {
		switch finding.Severity {
		case "critical":
			report.Summary.Critical++
		case "warning":
			report.Summary.Warning++
		case "info":
			report.Summary.Info++
		case "skipped":
			report.Summary.Skipped++
		}
	}
	return report
}

func runCheck(ctx context.Context, db *sql.DB, check Check) ([]Finding, error) {
	rows, err := db.QueryContext(ctx, check.Query)
	if err != nil {
		// Return the raw error so callers can inspect the PgError code and decide
		// whether an optional check is merely unavailable.
		return nil, err
	}
	defer rows.Close()
	var findings []Finding
	for rows.Next() {
		var finding Finding
		if err := rows.Scan(&finding.Severity, &finding.Category, &finding.Object, &finding.Message, &finding.Remediation); err != nil {
			return nil, err
		}
		findings = append(findings, finding)
	}
	return findings, rows.Err()
}

// IsMissingPgStatStatements reports whether err is the "relation
// pg_stat_statements does not exist" error.
func IsMissingPgStatStatements(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42P01" &&
		strings.Contains(pgErr.Message, `relation "pg_stat_statements" does not exist`)
}

// TranslateError rewrites the missing pg_stat_statements error into a hint.
func TranslateError(err error) error {
	if IsMissingPgStatStatements(err) {
		return fmt.Errorf("pg_stat_statements 扩展未启用；请在 postgres 里 CREATE EXTENSION pg_stat_statements; 或让 DBA 打开该扩展")
	}
	return err
}
