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

package tools

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

const (
	// queryRowLimit caps the rows a single query_read_only call can return so a
	// broad SELECT cannot exhaust the MCP response budget.
	queryRowLimit = 200
	// queryTimeout bounds server-side execution time.
	queryTimeout = 15 * time.Second
	// queryMaxBytes bounds the serialized result.
	queryMaxBytes = 256 * 1024
)

// openReadOnlyDB opens a libpq connection that cannot write. The read-only
// guarantee is enforced by the server through default_transaction_read_only, so
// it holds even if a statement bypasses the local SQL guard.
var openReadOnlyDB = sql.Open

var readOnlyPrefixes = []string{"select", "with", "show", "explain"}

// readOnlyAllowedPattern matches statements that are safe to run for inspection.
// The first keyword must be one of readOnlyPrefixes; everything else is rejected
// before reaching the server.
var leadingKeyword = regexp.MustCompile(`^\s*(?:\(|\s)*([a-z]+)`)

type queryInput struct {
	WorkspaceID  string `json:"workspace_id,omitempty" jsonschema:"Workspace ID"`
	BranchID     string `json:"branch_id,omitempty" jsonschema:"Branch ID (defaults to the workspace's default branch)"`
	DatabaseName string `json:"database_name,omitempty" jsonschema:"Database name (defaults to the branch default)"`
	RoleName     string `json:"role_name,omitempty" jsonschema:"Role/account name (defaults to the branch default)"`
	SQL          string `json:"sql" jsonschema:"A single read-only SQL statement (SELECT/WITH/SHOW/EXPLAIN)"`
	Limit        int    `json:"limit,omitempty" jsonschema:"Maximum rows to return (default 200, maximum 200)"`
}

type queryResult struct {
	Columns     []string `json:"columns"`
	Rows        [][]any  `json:"rows"`
	RowCount    int      `json:"row_count"`
	Truncated   bool     `json:"truncated"`
	Database    string   `json:"database,omitempty"`
	ExecutedSQL string   `json:"executed_sql"`
}

// validateReadOnlySQL rejects anything that is not a single read-only statement.
func validateReadOnlySQL(raw string) (string, error) {
	statement := strings.TrimSpace(raw)
	if statement == "" {
		return "", fmt.Errorf("sql is required")
	}
	// Reject multiple statements: a trailing semicolon is fine, an embedded one
	// is not. This keeps the guard from being bypassed by "SELECT 1; DELETE ...".
	trimmed := strings.TrimSuffix(statement, ";")
	if strings.Contains(trimmed, ";") {
		return "", fmt.Errorf("sql must contain exactly one statement")
	}
	match := leadingKeyword.FindStringSubmatch(strings.ToLower(trimmed))
	if len(match) < 2 {
		return "", fmt.Errorf("sql must start with SELECT, WITH, SHOW, or EXPLAIN")
	}
	keyword := match[1]
	for _, allowed := range readOnlyPrefixes {
		if keyword == allowed {
			return trimmed, nil
		}
	}
	return "", fmt.Errorf("sql must start with SELECT, WITH, SHOW, or EXPLAIN; got %q", keyword)
}

// readOnlyDSN adds server-enforced read-only and timeout options to a libpq URL.
func readOnlyDSN(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse connection URL: %w", err)
	}
	query := u.Query()
	existing := strings.TrimSpace(query.Get("options"))
	options := fmt.Sprintf("-c default_transaction_read_only=on -c statement_timeout=%d", queryTimeout.Milliseconds())
	if existing != "" {
		options = existing + " " + options
	}
	query.Set("options", options)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// runReadOnlyQuery resolves the branch connection, enforces read-only mode, and
// returns at most limit rows.
func (s *Server) runReadOnlyQuery(ctx context.Context, in queryInput) (queryResult, error) {
	statement, err := validateReadOnlySQL(in.SQL)
	if err != nil {
		return queryResult{}, err
	}
	workspaceID, err := s.workspaceID(in.WorkspaceID)
	if err != nil {
		return queryResult{}, err
	}
	limit := in.Limit
	if limit <= 0 || limit > queryRowLimit {
		limit = queryRowLimit
	}

	client, err := s.client(ctx)
	if err != nil {
		return queryResult{}, err
	}
	target, err := s.resolveTarget(ctx, client, workspaceID, in.BranchID)
	if err != nil {
		return queryResult{}, err
	}
	conn, err := client.ResolveConnection(ctx, byteplus.ResolveConnectionParams{
		WorkspaceID:  target.WorkspaceID,
		BranchID:     target.BranchID,
		DatabaseName: in.DatabaseName,
		AccountName:  in.RoleName,
	})
	if err != nil {
		return queryResult{}, err
	}
	rawURL, err := conn.URL()
	if err != nil {
		return queryResult{}, err
	}
	dsn, err := readOnlyDSN(rawURL)
	if err != nil {
		return queryResult{}, err
	}

	db, err := openReadOnlyDB("pgx", dsn)
	if err != nil {
		return queryResult{}, fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	defer db.Close()

	return collectQueryRows(ctx, db, statement, conn.DatabaseName, limit)
}

// openReadOnly resolves a branch connection with server-enforced read-only mode
// and returns it for the shared diagnostic checks. The caller must run cleanup.
func (s *Server) openReadOnly(ctx context.Context, workspaceIDInput, branchID, database, role string) (*sql.DB, string, func(), error) {
	workspaceID, err := s.workspaceID(workspaceIDInput)
	if err != nil {
		return nil, "", nil, err
	}
	client, err := s.client(ctx)
	if err != nil {
		return nil, "", nil, err
	}
	target, err := s.resolveTarget(ctx, client, workspaceID, branchID)
	if err != nil {
		return nil, "", nil, err
	}
	conn, err := client.ResolveConnection(ctx, byteplus.ResolveConnectionParams{
		WorkspaceID:  target.WorkspaceID,
		BranchID:     target.BranchID,
		DatabaseName: database,
		AccountName:  role,
	})
	if err != nil {
		return nil, "", nil, err
	}
	rawURL, err := conn.URL()
	if err != nil {
		return nil, "", nil, err
	}
	dsn, err := readOnlyDSN(rawURL)
	if err != nil {
		return nil, "", nil, err
	}
	db, err := openReadOnlyDB("pgx", dsn)
	if err != nil {
		return nil, "", nil, fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, "", nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return db, conn.DatabaseName, func() { _ = db.Close() }, nil
}

// collectQueryRows executes statement and reads at most limit rows. It is
// separate from connection resolution so the row handling can be tested directly.
func collectQueryRows(ctx context.Context, db *sql.DB, statement, database string, limit int) (queryResult, error) {
	queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := db.QueryContext(queryCtx, statement)
	if err != nil {
		return queryResult{}, translateQueryError(err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return queryResult{}, err
	}
	result := queryResult{Columns: columns, Database: database, ExecutedSQL: statement}
	for rows.Next() {
		if len(result.Rows) >= limit {
			result.Truncated = true
			break
		}
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return queryResult{}, err
		}
		for i, value := range values {
			if b, ok := value.([]byte); ok {
				values[i] = string(b)
			}
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return queryResult{}, translateQueryError(err)
	}
	result.RowCount = len(result.Rows)
	return result, nil
}

func translateQueryError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42P01" &&
		strings.Contains(pgErr.Message, `relation "pg_stat_statements" does not exist`) {
		return fmt.Errorf("pg_stat_statements is not enabled; run CREATE EXTENSION pg_stat_statements or ask a DBA")
	}
	return err
}
