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
	stdsql "database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/diagnose"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

// databaseTarget contains the two ways the PostgreSQL data-plane commands can
// obtain a libpq connection: a caller supplied URL or a BytePlus AIDAP
// workspace/branch resolved to a role connection string.
type databaseTarget struct {
	url         string
	workspaceID string
	branchID    string
	database    string
	role        string
}

// openPostgresDB opens a database/sql handle for the PostgreSQL data plane. It
// is a package variable so tests can substitute a fake handle and exercise the
// real query/advisors code paths without a live server.
var openPostgresDB = stdsql.Open

var collectPostgresQueryResults = collectPGXQueryResults

func newDatabaseToolsCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "db",
		Short: "Run PostgreSQL queries and schema tools",
	}
	query := newDBQueryCmd()
	dump := newDBDumpCmd()
	pull := newDBPullCmd()
	advisors := newDBAdvisorsCmd()
	ApplyCommandSpec(query, CommandSpec{Plane: PlaneData, Mutation: MutationWriteCapable, Resources: resources.ResourceRequirement{Project: resources.Optional, Workspace: resources.Required, Branch: resources.Optional}})
	ApplyCommandSpec(dump, CommandSpec{Plane: PlaneData, Mutation: MutationReadOnly, Resources: resources.ResourceRequirement{Project: resources.Optional, Workspace: resources.Required, Branch: resources.Optional}})
	ApplyCommandSpec(pull, CommandSpec{Plane: PlaneData, Mutation: MutationReadOnly, Resources: resources.ResourceRequirement{Project: resources.Optional, Workspace: resources.Required, Branch: resources.Optional}})
	ApplyCommandSpec(advisors, CommandSpec{Plane: PlaneData, Mutation: MutationReadOnly, Resources: resources.ResourceRequirement{Project: resources.Optional, Workspace: resources.Required, Branch: resources.Optional}})
	cmd.AddCommand(query, dump, pull, advisors)
	return cmd
}

func newDatabaseInspectCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "inspect",
		Short: "Inspect PostgreSQL database health and usage",
	}
	base := CommandSpec{
		Plane: PlaneData,
		Resources: resources.ResourceRequirement{
			Project:   resources.Optional,
			Workspace: resources.Required,
			Branch:    resources.Optional,
		},
	}
	dbCmd := &cobra.Command{
		Use:   "db",
		Short: "Inspect a PostgreSQL database",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("unknown inspect db command %q", args[0])
			}
			return cmd.Help()
		},
	}
	var dbTarget databaseTarget
	addDatabaseTargetFlags(dbCmd, &dbTarget)
	dbCmd.Flags().Bool("unaligned", false, "Print rows psql-style, pipe-separated (cannot combine with --output/-o)")

	children := make([]specCommand, 0, len(diagnose.InspectChecks))
	for _, check := range diagnose.InspectChecks {
		children = append(children, specCommand{
			Command: newInspectCheckCmd(check),
			Spec:    base.withMutation(MutationReadOnly),
		})
	}
	addSpecCommands(dbCmd, children)
	ApplyCommandSpec(dbCmd, base.withMutation(MutationReadOnly))
	cmd.AddCommand(dbCmd)
	return cmd
}

// newInspectCheckCmd builds one `inspect db <check>` leaf. Each check declares
// its own connection flags so no resource flag is inherited from the group.
func newInspectCheckCmd(check diagnose.InspectCheck) *cobra.Command {
	var target databaseTarget
	var unaligned bool
	cmd := &cobra.Command{
		Use:   check.Name,
		Short: check.Short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := sqlOutputFormat(cmd, unaligned)
			if err != nil {
				return err
			}
			return runPSQLTarget(cmd, target, check.Query, format)
		},
	}
	addDatabaseTargetFlags(cmd, &target)
	cmd.Flags().BoolVar(&unaligned, "unaligned", false, "Print rows psql-style, pipe-separated (cannot combine with --output/-o)")
	return cmd
}

func newDBQueryCmd() *cobra.Command {
	var target databaseTarget
	var file string
	var unaligned bool
	cmd := &cobra.Command{
		Use:   "query [sql]",
		Short: "Execute a SQL query against PostgreSQL",
		Long: `Execute a SQL query against PostgreSQL.

Results honor the global --output/-o flag (table, json, yaml, csv, or tsv), so
db query behaves like every other command. Use --unaligned for psql-style,
pipe-separated rows; it cannot be combined with an explicit --output.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sql, err := queryText(args, file)
			if err != nil {
				return err
			}
			g := fromCtx(cmd)
			format := g.Output
			if unaligned {
				if cmd.Flags().Changed("output") {
					return fmt.Errorf("--unaligned cannot be combined with --output/-o")
				}
				format = "unaligned"
			}
			return runPSQLTarget(cmd, target, sql, format)
		},
	}
	addDatabaseTargetFlags(cmd, &target)
	cmd.Flags().StringVarP(&file, "file", "f", "", "Read SQL from a file")
	cmd.Flags().BoolVar(&unaligned, "unaligned", false, "Print rows psql-style, pipe-separated (cannot combine with --output/-o)")
	return cmd
}

// dbDumpOptions carries the pg_dump switches for `db dump`. It exists so the
// dump execution path can be tested without building a Cobra command tree.
type dbDumpOptions struct {
	file       string
	dataOnly   bool
	schemaOnly bool
	rolesOnly  bool
	dryRun     bool
	reveal     bool
	masked     bool
}

func newDBDumpCmd() *cobra.Command {
	var target databaseTarget
	var opts dbDumpOptions
	cmd := &cobra.Command{
		Use:   "dump",
		Short: "Dump a PostgreSQL database with pg_dump",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDBDump(cmd, target, opts)
		},
	}
	addDatabaseTargetFlags(cmd, &target)
	cmd.Flags().StringVarP(&opts.file, "file", "f", "", "Write the dump to a file")
	cmd.Flags().BoolVar(&opts.dataOnly, "data-only", false, "Dump data only")
	cmd.Flags().BoolVar(&opts.schemaOnly, "schema-only", false, "Dump schema only")
	cmd.Flags().BoolVar(&opts.rolesOnly, "roles-only", false, "Dump roles only")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "Print the pg_dump command without executing it")
	cmd.Flags().BoolVar(&opts.reveal, "reveal", false, "With --dry-run, print an executable command with the password in plain text (sensitive)")
	cmd.Flags().BoolVar(&opts.masked, "masked", false, "With --dry-run, mask the password in the command output (default)")
	cmd.MarkFlagsMutuallyExclusive("data-only", "schema-only", "roles-only")
	return cmd
}

func runDBDump(cmd *cobra.Command, target databaseTarget, opts dbDumpOptions) error {
	if opts.dataOnly && opts.schemaOnly {
		return fmt.Errorf("--data-only and --schema-only are mutually exclusive")
	}
	// A dry run prints a command template. Without an explicit --reveal the
	// password must never reach stdout, or copying the output into a terminal
	// or a ticket leaks the credential.
	if !opts.dryRun && (opts.reveal || opts.masked) {
		return fmt.Errorf("--reveal and --masked can only be used with --dry-run")
	}
	if opts.reveal && opts.masked {
		return fmt.Errorf("--reveal cannot be combined with --masked")
	}
	url, err := resolveDatabaseURL(cmd, target)
	if err != nil {
		return err
	}
	bin, err := pgDumpBinary(opts.dryRun)
	if err != nil {
		return err
	}
	if target.workspaceID != "" && bin != "pg_dump" {
		client, err := fromCtx(cmd).NewVolcClient(cmd.Context())
		if err != nil {
			return err
		}
		if err := checkPostgresClientVersion(cmd, client, target.workspaceID, bin, "pg_dump"); err != nil {
			return err
		}
	}
	pgArgs := []string{"--no-password", "--dbname", url}
	switch {
	case opts.rolesOnly:
		pgArgs = append(pgArgs, "--roles-only")
	case opts.dataOnly:
		pgArgs = append(pgArgs, "--data-only")
	case opts.schemaOnly:
		pgArgs = append(pgArgs, "--schema-only")
	}
	if opts.file != "" {
		pgArgs = append(pgArgs, "--file", opts.file)
	}
	if opts.dryRun {
		displayArgs := pgArgs
		if !opts.reveal {
			fmt.Fprintln(cmd.ErrOrStderr(), "Notice: dry-run output is a command template with the password masked as *****; replace it with the real password before executing.")
			displayArgs = append([]string(nil), pgArgs...)
			displayArgs[2] = maskConnectionPassword(displayArgs[2])
		} else {
			fmt.Fprintln(cmd.ErrOrStderr(), "Warning: dry-run output contains a password; protect it like a secret.")
		}
		fmt.Fprintln(cmd.OutOrStdout(), bin+" "+strings.Join(displayArgs, " "))
		return nil
	}
	return runExternal(cmd, bin, pgArgs...)
}

func pgDumpBinary(dryRun bool) (string, error) {
	bin, err := exec.LookPath("pg_dump")
	if err == nil {
		return bin, nil
	}
	if dryRun {
		return "pg_dump", nil
	}
	return "", fmt.Errorf("pg_dump not found in PATH: %w", err)
}

func newDBPullCmd() *cobra.Command {
	var target databaseTarget
	var file string
	cmd := &cobra.Command{
		Use:   "pull [file]",
		Short: "Pull the PostgreSQL schema into a SQL file",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" && len(args) == 1 {
				file = args[0]
			}
			return runDBPull(cmd, target, file)
		},
	}
	addDatabaseTargetFlags(cmd, &target)
	cmd.Flags().StringVarP(&file, "file", "f", "", "Write the schema to a file")
	return cmd
}

func runDBPull(cmd *cobra.Command, target databaseTarget, file string) error {
	url, err := resolveDatabaseURL(cmd, target)
	if err != nil {
		return err
	}
	bin, err := exec.LookPath("pg_dump")
	if err != nil {
		return fmt.Errorf("pg_dump not found in PATH: %w", err)
	}
	if target.workspaceID != "" {
		client, err := fromCtx(cmd).NewVolcClient(cmd.Context())
		if err != nil {
			return err
		}
		if err := checkPostgresClientVersion(cmd, client, target.workspaceID, bin, "pg_dump"); err != nil {
			return err
		}
	}
	pgArgs := []string{"--no-password", "--schema-only", "--dbname", url}
	if file != "" {
		pgArgs = append(pgArgs, "--file", file)
	}
	return runExternal(cmd, bin, pgArgs...)
}

func newDBAdvisorsCmd() *cobra.Command {
	var target databaseTarget
	var unaligned bool
	cmd := &cobra.Command{
		Use:   "advisors",
		Short: "Check PostgreSQL for common security and performance issues",
		Long: `Run independent PostgreSQL health checks and report actionable findings.

Checks include dead tuples, missing primary keys, unused indexes, long
transactions, and slow queries when pg_stat_statements is available.
Unavailable optional checks are reported as skipped findings.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := sqlOutputFormat(cmd, unaligned)
			if err != nil {
				return err
			}
			return runDatabaseAdvisors(cmd, target, format)
		},
	}
	addDatabaseTargetFlags(cmd, &target)
	cmd.Flags().BoolVar(&unaligned, "unaligned", false, "Print rows psql-style, pipe-separated (cannot combine with --output/-o)")
	return cmd
}

func addDatabaseTargetFlags(cmd *cobra.Command, target *databaseTarget) {
	flags := cmd.Flags()
	flags.StringVar(&target.url, "db-url", "", "PostgreSQL connection URL")
	flags.StringVar(&target.workspaceID, "workspace-id", "", "PostgreSQL workspace ID")
	flags.StringVar(&target.branchID, "branch-id", "", "Branch ID (defaults to the workspace's default branch)")
	flags.StringVar(&target.database, "database-name", "", "Database name")
	flags.StringVar(&target.role, "role-name", "", "PostgreSQL role/account name")
	cmd.MarkFlagsMutuallyExclusive("db-url", "workspace-id")
}

func sqlOutputFormat(cmd *cobra.Command, unaligned bool) (string, error) {
	if unaligned {
		if cmd.Flags().Changed("output") {
			return "", fmt.Errorf("--unaligned cannot be combined with --output/-o")
		}
		return "unaligned", nil
	}
	return fromCtx(cmd).Output, nil
}

func queryText(args []string, file string) (string, error) {
	if file != "" {
		body, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("read SQL file: %w", err)
		}
		return string(body), nil
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		return "", fmt.Errorf("SQL is required; pass it as an argument or with --file")
	}
	return args[0], nil
}

func resolveDatabaseURL(cmd *cobra.Command, target databaseTarget) (string, error) {
	connectionURL, _, err := resolveDatabaseTarget(cmd, target)
	return connectionURL, err
}

func runPSQLTarget(cmd *cobra.Command, target databaseTarget, sql, format string) error {
	connectionURL, _, err := resolveDatabaseTarget(cmd, target)
	if err != nil {
		return err
	}
	results, err := collectPostgresQueryResults(cmd.Context(), connectionURL, sql)
	if err != nil {
		return fmt.Errorf("execute PostgreSQL query: %w", translatePostgreSQLQueryError(err))
	}
	return writeSQLResults(cmd, results, format)
}

func collectPGXQueryResults(ctx context.Context, connectionURL, statement string) ([]sqlResult, error) {
	conn, err := pgx.Connect(ctx, connectionURL)
	if err != nil {
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer conn.Close(ctx)

	multiResult := conn.PgConn().Exec(ctx, statement)
	var results []sqlResult
	for multiResult.NextResult() {
		reader := multiResult.ResultReader()
		fields := reader.FieldDescriptions()
		if len(fields) == 0 {
			if _, err := reader.Close(); err != nil {
				return nil, err
			}
			continue
		}
		result := sqlResult{columns: make([]string, len(fields))}
		for i, field := range fields {
			result.columns[i] = field.Name
		}
		for reader.NextRow() {
			rawValues := reader.Values()
			row := make([]any, len(rawValues))
			for i, rawValue := range rawValues {
				if rawValue == nil {
					continue
				}
				if err := conn.TypeMap().Scan(fields[i].DataTypeOID, pgtype.TextFormatCode, rawValue, &row[i]); err != nil {
					row[i] = string(rawValue)
				}
			}
			result.values = append(result.values, row)
		}
		if _, err := reader.Close(); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	if err := multiResult.Close(); err != nil {
		return nil, err
	}
	return results, nil
}

type sqlResult struct {
	columns []string
	values  [][]any
}

func collectSQLResults(rows *stdsql.Rows) ([]sqlResult, error) {
	var results []sqlResult
	for {
		columns, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		result := sqlResult{columns: columns}
		for rows.Next() {
			row := make([]any, len(columns))
			dest := make([]any, len(columns))
			for i := range row {
				dest[i] = &row[i]
			}
			if err := rows.Scan(dest...); err != nil {
				return nil, err
			}
			result.values = append(result.values, row)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		results = append(results, result)
		if !rows.NextResultSet() {
			break
		}
	}
	return results, nil
}

func writeSQLResults(cmd *cobra.Command, results []sqlResult, format string) error {
	if len(results) == 1 {
		return writeSQLResult(cmd, results[0].columns, results[0].values, format)
	}
	out := cmd.OutOrStdout()
	if format == "json" || format == "yaml" {
		payload := make([]map[string]any, 0, len(results))
		for _, result := range results {
			payload = append(payload, map[string]any{
				"columns": result.columns,
				"rows":    sqlRowsAsObjects(result.columns, result.values),
			})
		}
		if format == "json" {
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			return enc.Encode(payload)
		}
		return yaml.NewEncoder(out).Encode(payload)
	}
	for i, result := range results {
		if i > 0 && format == "table" {
			fmt.Fprintln(out)
		}
		if err := writeSQLResult(cmd, result.columns, result.values, format); err != nil {
			return err
		}
	}
	return nil
}

func sqlRowsAsObjects(columns []string, values [][]any) []map[string]any {
	rows := make([]map[string]any, 0, len(values))
	for _, valuesRow := range values {
		row := make(map[string]any, len(columns))
		for i, column := range columns {
			if i < len(valuesRow) {
				row[column] = normalizeSQLValue(valuesRow[i])
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func translatePostgreSQLQueryError(err error) error {
	return diagnose.TranslateError(err)
}

// resolveDatabaseTarget turns a command's database target into a connection
// URL. An explicit --db-url is a complete target and bypasses the control
// plane; otherwise the workspace/branch levels are resolved through the same
// resource context every other command uses.
func resolveDatabaseTarget(cmd *cobra.Command, target databaseTarget) (connectionURL string, resolved resources.ResourceContext, err error) {
	if strings.TrimSpace(target.url) != "" {
		connectionURL, err = psqlConnectionURL(byteplus.DBAccountConnection{ConnectionURL: target.url})
		return connectionURL, resources.ResourceContext{}, err
	}
	if strings.TrimSpace(target.workspaceID) == "" {
		// --db-url is the alternative to a workspace target, so this command
		// names both instead of the generic resource message.
		return "", resources.ResourceContext{}, fmt.Errorf("no database target selected\n\nRun:\n  byteplus-postgresql-cli workspaces list\n\nThen retry with:\n  --db-url <url> or --workspace-id <workspace-id>")
	}
	g := fromCtx(cmd)
	client, err := g.NewVolcClient(cmd.Context())
	if err != nil {
		return "", resources.ResourceContext{}, err
	}
	picked, err := pickWorkspaceForCommand(cmd.Context(), client, g.ProjectID, target.workspaceID)
	if err != nil {
		return "", resources.ResourceContext{}, err
	}
	resolved, err = newResourceResolver(client).Resolve(cmd.Context(), resources.ResolveInput{
		ProjectID:   g.ProjectID,
		WorkspaceID: picked,
		BranchID:    target.branchID,
	}, resources.ResourceRequirement{
		Project:   resources.Optional,
		Workspace: resources.Required,
		Branch:    resources.Optional,
	})
	if err != nil {
		return "", resources.ResourceContext{}, err
	}
	conn, err := resolveConnection(cmd.Context(), client, resolved.WorkspaceID, resolved.BranchID, "", target.database, target.role)
	if err != nil {
		return "", resources.ResourceContext{}, err
	}
	connectionURL, err = psqlConnectionURL(conn)
	return connectionURL, resolved, err
}

// writeSQLResult renders a query result set in the requested global output
// format. It is deliberately self-contained rather than routed through the
// shared writer package: that writer snake_cases keys/headers for Go struct
// fields, which would silently rewrite arbitrary SQL column aliases. Here the
// exact column names and order are preserved across every format.
func writeSQLResult(cmd *cobra.Command, columns []string, values [][]any, format string) error {
	out := cmd.OutOrStdout()
	switch format {
	case "unaligned":
		return writeSQLUnaligned(out, values)
	case "csv":
		return writeSQLSeparated(out, columns, values, ",")
	case "json":
		return writeSQLJSON(out, columns, values)
	case "yaml":
		return writeSQLYAML(out, columns, values)
	case "table":
		return writeSQLTable(out, columns, values)
	default:
		// Keep tsv as a raw, machine-readable tab-separated format.
		return writeSQLSeparated(out, columns, values, "\t")
	}
}

// writeSQLUnaligned prints psql-style, pipe-separated rows without a header.
func writeSQLUnaligned(out io.Writer, values [][]any) error {
	for _, row := range values {
		for i, value := range row {
			if i > 0 {
				fmt.Fprint(out, "|")
			}
			fmt.Fprint(out, value)
		}
		fmt.Fprintln(out)
	}
	return nil
}

// writeSQLSeparated prints a header row plus data rows joined by sep.
func writeSQLSeparated(out io.Writer, columns []string, values [][]any, sep string) error {
	fmt.Fprintln(out, strings.Join(columns, sep))
	for _, row := range values {
		cells := make([]string, len(row))
		for i, value := range row {
			cells[i] = fmt.Sprint(value)
		}
		fmt.Fprintln(out, strings.Join(cells, sep))
	}
	return nil
}

// writeSQLTable renders SQL results as an aligned, borderless ASCII table.
// SQL column names are preserved exactly as returned by PostgreSQL, including
// aliases and their order.
func writeSQLTable(out io.Writer, columns []string, values [][]any) error {
	table := tablewriter.NewWriter(out)
	table.SetHeader(columns)
	table.SetAutoWrapText(false)
	table.SetBorder(false)
	table.SetHeaderLine(false)
	table.SetColumnSeparator(" ")
	for _, row := range values {
		cells := make([]string, len(row))
		for i, value := range row {
			cells[i] = fmt.Sprint(normalizeSQLValue(value))
		}
		table.Append(cells)
	}
	table.Render()
	return nil
}

// writeSQLJSON emits the result as an array of objects, one per row, with
// column order preserved (encoding/json would otherwise sort map keys).
func writeSQLJSON(out io.Writer, columns []string, values [][]any) error {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for r, row := range values {
		if r > 0 {
			buf.WriteByte(',')
		}
		buf.WriteByte('{')
		for c, col := range columns {
			if c > 0 {
				buf.WriteByte(',')
			}
			key, err := json.Marshal(col)
			if err != nil {
				return err
			}
			buf.Write(key)
			buf.WriteByte(':')
			val, err := json.Marshal(normalizeSQLValue(row[c]))
			if err != nil {
				return err
			}
			buf.Write(val)
		}
		buf.WriteByte('}')
	}
	buf.WriteByte(']')
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, buf.Bytes(), "", "  "); err != nil {
		return err
	}
	pretty.WriteByte('\n')
	_, err := out.Write(pretty.Bytes())
	return err
}

// writeSQLYAML emits the result as a sequence of mappings, preserving column
// order via explicit yaml nodes.
func writeSQLYAML(out io.Writer, columns []string, values [][]any) error {
	root := &yaml.Node{Kind: yaml.SequenceNode}
	for _, row := range values {
		mapping := &yaml.Node{Kind: yaml.MappingNode}
		for c, col := range columns {
			keyNode := &yaml.Node{}
			keyNode.SetString(col)
			valNode := &yaml.Node{}
			if err := valNode.Encode(normalizeSQLValue(row[c])); err != nil {
				return err
			}
			mapping.Content = append(mapping.Content, keyNode, valNode)
		}
		root.Content = append(root.Content, mapping)
	}
	enc := yaml.NewEncoder(out)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return err
	}
	return enc.Close()
}

// normalizeSQLValue makes a scanned driver value safe for structured encoding:
// []byte (text/bytea columns) is rendered as a string rather than a base64
// blob / byte list, while other types are encoded natively (numbers as numbers,
// NULL as null, bool as bool).
func normalizeSQLValue(value any) any {
	if b, ok := value.([]byte); ok {
		return string(b)
	}
	return value
}

func runExternal(cmd *cobra.Command, bin string, args ...string) error {
	process := exec.CommandContext(cmd.Context(), bin, args...)
	process.Stdin = cmd.InOrStdin()
	process.Stdout = cmd.OutOrStdout()
	process.Stderr = cmd.ErrOrStderr()
	return process.Run()
}
