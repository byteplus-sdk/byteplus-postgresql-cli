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
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/diagnose"
)

type inspectInput struct {
	WorkspaceID  string `json:"workspace_id,omitempty" jsonschema:"Workspace ID"`
	BranchID     string `json:"branch_id,omitempty" jsonschema:"Branch ID (defaults to the workspace's default branch)"`
	DatabaseName string `json:"database_name,omitempty" jsonschema:"Database name (defaults to the branch default)"`
	RoleName     string `json:"role_name,omitempty" jsonschema:"Role/account name (defaults to the branch default)"`
	Check        string `json:"check" jsonschema:"Diagnostic to run: db-stats, index-stats, table-stats, role-stats, long-running-queries, locks, blocking, replication-slots, vacuum-stats, traffic-profile, outliers, calls, or bloat"`
}

type inspectResult struct {
	Check     string   `json:"check"`
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	RowCount  int      `json:"row_count"`
	Truncated bool     `json:"truncated"`
	Database  string   `json:"database,omitempty"`
}

// registerInspectTools exposes the named `inspect db` diagnostics, which reuse
// the exact SQL the CLI runs.
func registerInspectTools(s *mcp.Server, state *Server) {
	addTool(s, state, &mcp.Tool{
		Name:        "inspect_database",
		Title:       "Inspect database health",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Run one named read-only diagnostic against a branch database. Checks: " +
			strings.Join(diagnose.InspectCheckNames(), ", ") + ".",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in inspectInput) (*mcp.CallToolResult, any, error) {
			check, ok := diagnose.InspectCheckByName(strings.TrimSpace(in.Check))
			if !ok {
				return toolError(fmt.Errorf("unknown check %q; available: %s",
					in.Check, strings.Join(diagnose.InspectCheckNames(), ", ")))
			}
			db, databaseName, cleanup, err := state.openReadOnly(ctx, in.WorkspaceID, in.BranchID, in.DatabaseName, in.RoleName)
			if err != nil {
				return toolError(err)
			}
			defer cleanup()

			result, err := collectQueryRows(ctx, db, check.Query, databaseName, queryRowLimit)
			if err != nil {
				return toolError(err)
			}
			return resultJSON(inspectResult{
				Check:     check.Name,
				Columns:   result.Columns,
				Rows:      result.Rows,
				RowCount:  result.RowCount,
				Truncated: result.Truncated,
				Database:  result.Database,
			})
		})
}
