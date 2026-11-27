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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

type emptyInput struct{}
type listInput struct {
	Search string `json:"search,omitempty" jsonschema:"Filter results by name or ID"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"Number of results to return (default 10, 0=100, maximum 100)"`
	Offset int    `json:"offset,omitempty" jsonschema:"Number of results to skip (default 0)"`
}
type workspaceListInput struct {
	listInput
	ProjectName string `json:"project_name,omitempty" jsonschema:"Filter workspaces by the project name they belong to"`
}
type workspaceInput struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
}
type branchListInput struct {
	listInput
	WorkspaceID string `json:"workspace_id,omitempty" jsonschema:"Workspace ID"`
	BranchID    string `json:"branch_id,omitempty" jsonschema:"Branch ID (defaults to the workspace's default branch)"`
}
type branchInput struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	BranchID    string `json:"branch_id,omitempty"`
}
type operationsListInput struct {
	listInput
	WorkspaceID string `json:"workspace_id,omitempty" jsonschema:"Workspace ID"`
}

func registerCommonTools(s *mcp.Server, state *Server) {
	addTool(s, state, &mcp.Tool{Name: "workspaces_list", Title: "List workspaces", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "List one page of PostgreSQL workspaces. Use search and pagination to continue the results."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceListInput) (*mcp.CallToolResult, any, error) {
			page, err := normalizeListInput(in.listInput)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.ListWorkspaces(ctx, byteplus.ListWorkspacesParams{
				ProjectName: in.ProjectName,
				Search:      in.Search,
				Limit:       page.Limit,
				Offset:      page.Offset,
			})
			if err != nil {
				return toolError(err)
			}
			return resultJSON(newWorkspacesPage(result, page))
		})
	addTool(s, state, &mcp.Tool{Name: "workspace_get", Title: "Get workspace", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "Get PostgreSQL workspace details."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceInput) (*mcp.CallToolResult, any, error) {
			id, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeWorkspaceDetail(ctx, id)
			if err != nil {
				return toolError(err)
			}
			return resultJSON(result)
		})
	addTool(s, state, &mcp.Tool{Name: "branches_list", Title: "List branches", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "List one page of branches in a PostgreSQL workspace. Use search and pagination to continue the results."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in branchListInput) (*mcp.CallToolResult, any, error) {
			id, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			page, err := normalizeListInput(in.listInput)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeBranches(ctx, byteplus.DescribeBranchesParams{
				WorkspaceID: id,
				Search:      in.Search,
				Limit:       page.Limit,
				Offset:      page.Offset,
			})
			if err != nil {
				return toolError(err)
			}
			return resultJSON(newBranchesPage(result, page))
		})
	addTool(s, state, &mcp.Tool{Name: "branch_get", Title: "Get branch", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "Get PostgreSQL branch details."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in branchInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			if in.BranchID == "" {
				return toolError(fmt.Errorf("branch_id is required"))
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeBranchDetail(ctx, ws, in.BranchID)
			if err != nil {
				return toolError(err)
			}
			return resultJSON(result)
		})
	addTool(s, state, &mcp.Tool{Name: "computes_list", Title: "List computes", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "List one page of PostgreSQL branch computes. Use pagination to continue the results."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in branchListInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			page, err := normalizeListInput(in.listInput)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			branch, err := client.ResolveDefaultBranchID(ctx, ws, in.BranchID)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeComputes(ctx, ws, branch, byteplus.ServiceTypeDatabase)
			if err != nil {
				return toolError(err)
			}
			return resultJSON(newComputesPage(result, page))
		})
	addTool(s, state, &mcp.Tool{Name: "databases_list", Title: "List databases", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "List one page of databases on a PostgreSQL branch. Use search and pagination to continue the results."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in branchListInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			page, err := normalizeListInput(in.listInput)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			branch, err := client.ResolveDefaultBranchID(ctx, ws, in.BranchID)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeDatabases(ctx, byteplus.DescribeDatabasesParams{
				WorkspaceID: ws,
				BranchID:    branch,
				Search:      in.Search,
				Limit:       page.Limit,
				Offset:      page.Offset,
			})
			if err != nil {
				return toolError(err)
			}
			return resultJSON(newDatabasesPage(result, page))
		})
	addTool(s, state, &mcp.Tool{Name: "roles_list", Title: "List roles", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "List one page of database roles on a PostgreSQL branch. Use search and pagination to continue the results."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in branchListInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			page, err := normalizeListInput(in.listInput)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			branch, err := client.ResolveDefaultBranchID(ctx, ws, in.BranchID)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeDBAccounts(ctx, byteplus.DescribeDBAccountsParams{
				WorkspaceID: ws,
				BranchID:    branch,
				Search:      in.Search,
				Limit:       page.Limit,
				Offset:      page.Offset,
			})
			if err != nil {
				return toolError(err)
			}
			return resultJSON(newAccountsPage(result, page))
		})
	addTool(s, state, &mcp.Tool{Name: "operations_list", Title: "List operations", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "List one page of PostgreSQL workspace operations. Use pagination to continue the results."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in operationsListInput) (*mcp.CallToolResult, any, error) {
			page, err := normalizeListInput(in.listInput)
			if err != nil {
				return toolError(err)
			}
			workspaceID, err := state.optionalWorkspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeOperations(ctx, byteplus.DescribeOperationsParams{
				WorkspaceID: workspaceID,
				Limit:       page.Limit,
				Offset:      page.Offset,
			})
			if err != nil {
				return toolError(err)
			}
			return resultJSON(newOperationsPage(result, page))
		})
	addTool(s, state, &mcp.Tool{
		Name:        "query_read_only",
		Title:       "Run read-only SQL",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Run a single read-only SQL statement (SELECT/WITH/SHOW/EXPLAIN) against a branch database. " +
			"Executes in a server-enforced read-only transaction with a 15s timeout and returns at most 200 rows.",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in queryInput) (*mcp.CallToolResult, any, error) {
			result, err := state.runReadOnlyQuery(ctx, in)
			if err != nil {
				return toolError(err)
			}
			return resultJSON(result)
		})
}

func registerBytePlusTools(_ *mcp.Server, _ *Server) {}
