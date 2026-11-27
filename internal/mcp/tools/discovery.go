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

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/diagnose"
)

type projectListInput struct {
	Search string `json:"search,omitempty" jsonschema:"Filter projects by name"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"Number of results to return (default 10, 0=100, maximum 100)"`
	Offset int    `json:"offset,omitempty" jsonschema:"Number of results to skip (default 0)"`
}

type projectsPage struct {
	Projects   []byteplus.Project `json:"projects"`
	Total      int                `json:"total"`
	Limit      int                `json:"limit"`
	Offset     int                `json:"offset"`
	HasMore    bool               `json:"has_more"`
	NextOffset *int               `json:"next_offset,omitempty"`
}

type endpointsPage struct {
	Endpoints  []byteplus.Endpoint `json:"endpoints"`
	BranchID   string              `json:"branch_id"`
	ComputeID  string              `json:"compute_id"`
	Total      int                 `json:"total"`
	HasMore    bool                `json:"has_more"`
	NextOffset *int                `json:"next_offset,omitempty"`
}

type tagsPage struct {
	Tags  []byteplus.WorkspaceTag `json:"tags"`
	Total int                     `json:"total"`
}

type advisorCheckInput struct {
	WorkspaceID  string `json:"workspace_id,omitempty" jsonschema:"Workspace ID"`
	BranchID     string `json:"branch_id,omitempty" jsonschema:"Branch ID (defaults to the workspace's default branch)"`
	DatabaseName string `json:"database_name,omitempty" jsonschema:"Database name (defaults to the branch default)"`
	RoleName     string `json:"role_name,omitempty" jsonschema:"Role/account name (defaults to the branch default)"`
}

// registerDiscoveryTools adds project and endpoint visibility, which the
// control-plane tools otherwise left out.
func registerDiscoveryTools(s *mcp.Server, state *Server) {
	addTool(s, state, &mcp.Tool{
		Name:        "projects_list",
		Title:       "List projects",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "List one page of BytePlus billing projects visible to the current user. Workspaces belong to a project, so this is the entry point when the default project has no matching workspace.",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in projectListInput) (*mcp.CallToolResult, any, error) {
			page, err := normalizeListInput(listInput{Search: in.Search, Limit: in.Limit, Offset: in.Offset})
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.ListProjects(ctx, page.Limit, page.Offset, in.Search)
			if err != nil {
				return toolError(err)
			}
			metadata := page.Metadata(len(result.Projects), result.Total)
			return resultJSON(projectsPage{
				Projects:   result.Projects,
				Total:      result.Total,
				Limit:      page.Limit,
				Offset:     page.Offset,
				HasMore:    metadata.HasMore,
				NextOffset: metadata.NextOffset,
			})
		})

	addTool(s, state, &mcp.Tool{
		Name:        "endpoints_list",
		Title:       "List endpoints",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "List the network endpoints (public or private addresses) for a branch's primary database compute. Use this to discover how clients connect to the database.",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in branchInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			branch, computeID, err := client.ResolvePrimaryDatabaseComputeID(ctx, ws, in.BranchID)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeWorkspaceEndpoints(ctx, byteplus.DescribeWorkspaceEndpointsParams{
				WorkspaceID: ws,
				BranchID:    branch,
				ComputeID:   computeID,
			})
			if err != nil {
				return toolError(err)
			}
			endpoints := result.Endpoints
			if endpoints == nil {
				endpoints = []byteplus.Endpoint{}
			}
			return resultJSON(endpointsPage{
				Endpoints: endpoints,
				BranchID:  branch,
				ComputeID: computeID,
				Total:     len(result.Endpoints),
			})
		})

	addTool(s, state, &mcp.Tool{
		Name:        "tags_list",
		Title:       "List workspace tags",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "List the key/value tags attached to a PostgreSQL workspace.",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			workspace, err := client.DescribeWorkspaceDetail(ctx, ws)
			if err != nil {
				return toolError(err)
			}
			tags := workspace.Tags
			if tags == nil {
				tags = []byteplus.WorkspaceTag{}
			}
			return resultJSON(tagsPage{Tags: tags, Total: len(tags)})
		})
}

// registerDiagnosticTools adds the shared read-only health checks.
func registerDiagnosticTools(s *mcp.Server, state *Server) {
	addTool(s, state, &mcp.Tool{
		Name:        "advisors_check",
		Title:       "Run health advisors",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Run PostgreSQL health checks (dead tuples, missing primary keys, unused indexes, long transactions, slow queries) and return structured findings with severity and remediation. Checks that cannot run are reported as skipped.",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in advisorCheckInput) (*mcp.CallToolResult, any, error) {
			db, _, cleanup, err := state.openReadOnly(ctx, in.WorkspaceID, in.BranchID, in.DatabaseName, in.RoleName)
			if err != nil {
				return toolError(err)
			}
			defer cleanup()
			return resultJSON(diagnose.RunAdvisors(ctx, db))
		})
}

type computeInput struct {
	WorkspaceID string `json:"workspace_id,omitempty" jsonschema:"Workspace ID"`
	ComputeID   string `json:"compute_id" jsonschema:"Compute ID"`
}

type overviewPage struct {
	Overviews []byteplus.WorkspaceOverview `json:"overviews"`
	Total     int                          `json:"total"`
}

// registerOverviewTools adds the remaining single-resource lookups.
func registerOverviewTools(s *mcp.Server, state *Server) {
	addTool(s, state, &mcp.Tool{
		Name:        "branches_default",
		Title:       "Get default branch",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Get the workspace's default branch, which is used whenever a branch_id is omitted.",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeDefaultBranch(ctx, ws)
			if err != nil {
				return toolError(err)
			}
			return resultJSON(result)
		})

	addTool(s, state, &mcp.Tool{
		Name:        "computes_get",
		Title:       "Get compute",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Get one compute's details, including status, role, and autoscaling limits.",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in computeInput) (*mcp.CallToolResult, any, error) {
			ws, err := state.workspaceID(in.WorkspaceID)
			if err != nil {
				return toolError(err)
			}
			if strings.TrimSpace(in.ComputeID) == "" {
				return toolError(fmt.Errorf("compute_id is required"))
			}
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeComputeDetail(ctx, ws, in.ComputeID)
			if err != nil {
				return toolError(err)
			}
			return resultJSON(result)
		})

	addTool(s, state, &mcp.Tool{
		Name:        "workspace_overview",
		Title:       "Get workspace overview",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Show workspace counts by engine type and status (running, stopped, error, and so on).",
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
			client, err := state.client(ctx)
			if err != nil {
				return toolError(err)
			}
			result, err := client.DescribeWorkspaceOverview(ctx, byteplus.WorkspaceOverviewParams{})
			if err != nil {
				return toolError(err)
			}
			overviews := result.Overviews
			if overviews == nil {
				overviews = []byteplus.WorkspaceOverview{}
			}
			return resultJSON(overviewPage{Overviews: overviews, Total: len(overviews)})
		})
}
