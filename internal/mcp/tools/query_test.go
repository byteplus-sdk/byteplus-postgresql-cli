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
	"net/url"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

func TestValidateReadOnlySQLAcceptsInspectionStatements(t *testing.T) {
	for _, statement := range []string{
		"SELECT 1",
		"select * from users",
		"  SELECT count(*) FROM users;  ",
		"WITH t AS (SELECT 1) SELECT * FROM t",
		"SHOW search_path",
		"EXPLAIN SELECT 1",
		"(SELECT 1) UNION (SELECT 2)",
	} {
		got, err := validateReadOnlySQL(statement)
		require.NoError(t, err, "statement %q should be accepted", statement)
		require.NotEmpty(t, got)
	}
}

func TestValidateReadOnlySQLRejectsWrites(t *testing.T) {
	for _, statement := range []string{
		"DELETE FROM users",
		"UPDATE users SET name = 'x'",
		"INSERT INTO users VALUES (1)",
		"DROP TABLE users",
		"CREATE TABLE t (id int)",
		"TRUNCATE users",
		"GRANT ALL ON users TO public",
		"COPY users TO STDOUT",
		"VACUUM FULL users",
		"SET default_transaction_read_only = off",
	} {
		_, err := validateReadOnlySQL(statement)
		require.Error(t, err, "statement %q should be rejected", statement)
	}
}

func TestValidateReadOnlySQLRejectsMultipleStatements(t *testing.T) {
	for _, statement := range []string{
		"SELECT 1; DELETE FROM users",
		"SELECT 1; SELECT 2",
		"SELECT 1; DROP TABLE users;",
	} {
		_, err := validateReadOnlySQL(statement)
		require.ErrorContains(t, err, "exactly one statement", "statement %q", statement)
	}
}

func TestValidateReadOnlySQLRejectsEmpty(t *testing.T) {
	for _, statement := range []string{"", "   ", "\n\t"} {
		_, err := validateReadOnlySQL(statement)
		require.ErrorContains(t, err, "sql is required")
	}
}

func TestValidateReadOnlySQLTrimsTrailingSemicolon(t *testing.T) {
	got, err := validateReadOnlySQL("SELECT 1;")
	require.NoError(t, err)
	require.Equal(t, "SELECT 1", got)
}

func TestReadOnlyDSNForcesReadOnlyTransactionAndTimeout(t *testing.T) {
	dsn, err := readOnlyDSN("postgresql://user:pass@host:5432/aidb?sslmode=require")
	require.NoError(t, err)

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	options := u.Query().Get("options")
	require.Contains(t, options, "default_transaction_read_only=on")
	require.Contains(t, options, "statement_timeout=15000")
	// The original parameters must survive.
	require.Equal(t, "require", u.Query().Get("sslmode"))
	require.Equal(t, "host:5432", u.Host)
	password, _ := u.User.Password()
	require.Equal(t, "pass", password)
}

func TestReadOnlyDSNKeepsExistingOptions(t *testing.T) {
	dsn, err := readOnlyDSN("postgresql://host/aidb?options=-c%20search_path%3Dpublic")
	require.NoError(t, err)

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	options := u.Query().Get("options")
	require.Contains(t, options, "search_path=public")
	require.Contains(t, options, "default_transaction_read_only=on")
}

func TestReadOnlyDSNRejectsInvalidURL(t *testing.T) {
	_, err := readOnlyDSN("://bad url")
	require.Error(t, err)
}

func TestCollectQueryRowsReadsValues(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectQuery("SELECT id, name").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).
			AddRow(int64(1), []byte("alice")).
			AddRow(int64(2), "bob"))

	result, err := collectQueryRows(context.Background(), db, "SELECT id, name", "aidb", queryRowLimit)
	require.NoError(t, err)
	require.Equal(t, []string{"id", "name"}, result.Columns)
	require.Equal(t, 2, result.RowCount)
	require.False(t, result.Truncated)
	require.Equal(t, "aidb", result.Database)
	// []byte columns must be rendered as readable strings.
	require.Equal(t, "alice", result.Rows[0][1])
	require.Equal(t, int64(2), result.Rows[1][0])
}

func TestCollectQueryRowsTruncatesAtLimit(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	rows := sqlmock.NewRows([]string{"id"})
	for i := 0; i < 5; i++ {
		rows.AddRow(int64(i))
	}
	mock.ExpectQuery("SELECT id").WillReturnRows(rows)

	result, err := collectQueryRows(context.Background(), db, "SELECT id", "aidb", 3)
	require.NoError(t, err)
	require.Len(t, result.Rows, 3)
	require.Equal(t, 3, result.RowCount)
	require.True(t, result.Truncated)
}

func TestCollectQueryRowsTranslatesMissingPgStatStatements(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectQuery("SELECT query").WillReturnError(&pgconn.PgError{
		Code:    "42P01",
		Message: `relation "pg_stat_statements" does not exist`,
	})

	_, err = collectQueryRows(context.Background(), db, "SELECT query FROM pg_stat_statements", "aidb", queryRowLimit)
	require.ErrorContains(t, err, "pg_stat_statements is not enabled")
}

func TestCollectQueryRowsSurfacesServerErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectQuery("SELECT 1").WillReturnError(&pgconn.PgError{Code: "42601", Message: "syntax error"})

	_, err = collectQueryRows(context.Background(), db, "SELECT 1", "aidb", queryRowLimit)
	require.ErrorContains(t, err, "syntax error")
}
