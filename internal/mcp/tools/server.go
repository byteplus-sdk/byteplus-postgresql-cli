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
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/common"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/pagination"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

const (
	maxResultBytes = 256 * 1024

	serverName         = "byteplus-postgresql-cli"
	serverInstructions = "Manage BytePlus AIDAP PostgreSQL workspaces, branches, computes, databases, roles, " +
		"operations, and branch database diagnostics. Every tool is read-only."
)

// Server is one MCP server instance backed by a resolved credential strategy.
type Server struct {
	opts     Options
	provider byteplus.Provider
}

// New builds a Server and applies the process-wide provider override so the
// shared credential resolver targets the same provider the tools do.
func New(opts Options) (*Server, error) {
	if err := ValidateOptions(opts); err != nil {
		return nil, err
	}
	byteplus.SetProviderOverride(opts.provider())
	return &Server{opts: opts, provider: opts.provider()}, nil
}

// RegisterTools is the single registration entry point for both transports.
func RegisterTools(s *mcp.Server, opts Options) error {
	server, err := New(opts)
	if err != nil {
		return err
	}
	server.register(s)
	return nil
}

func (s *Server) register(m *mcp.Server) {
	registerCommonTools(m, s)
	registerDiscoveryTools(m, s)
	registerDiagnosticTools(m, s)
	registerInspectTools(m, s)
	registerOverviewTools(m, s)
	switch s.provider {
	case byteplus.ProviderBytePlus:
		registerBytePlusTools(m, s)
	}
}

func (s *Server) registerProviderTools(m *mcp.Server) {
	switch s.provider {
	case byteplus.ProviderBytePlus:
		registerBytePlusTools(m, s)
	}
}

// Implementation is the MCP serverInfo both transports report.
func Implementation(version string) *mcp.Implementation {
	return &mcp.Implementation{
		Name: serverName, Title: "BytePlus PostgreSQL CLI", Version: serverVersion(version),
	}
}

// Instructions describes the catalog to MCP clients.
func Instructions() string { return serverInstructions }

func serverVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return "dev"
	}
	return version
}

// config resolves the credential set for one tool call. Request-scoped STS
// credentials from a hosted transport win outright; otherwise the local AK/SK /
// console-login profile resolution applies, which keeps `mcp serve` behaviour
// identical to the CLI.
func (s *Server) config(ctx context.Context) (byteplus.Config, error) {
	if credentials, ok := common.RequestCredentialsFromContext(ctx); ok {
		spec, err := byteplus.ProviderSpecFor(s.provider)
		if err != nil {
			return byteplus.Config{}, err
		}
		region := strings.TrimSpace(credentials.Region)
		if region == "" {
			region = spec.DefaultRegion
		}
		return byteplus.Config{
			Provider:        s.provider,
			AccessKeyID:     credentials.AccessKeyID,
			SecretAccessKey: credentials.SecretAccessKey,
			SessionToken:    credentials.SessionToken,
			Region:          region,
			Endpoint:        spec.AIDAPEndpoint(region),
			// Signin-issued STS is scoped to the ServiceCode declared when the
			// OAuth client was registered.
			CallerService: s.opts.ServiceCode,
		}, nil
	}
	return byteplus.ResolveConfig(ctx)
}

// client builds one AIDAP client for a tool call.
func (s *Server) client(ctx context.Context) (*byteplus.Client, error) {
	cfg, err := s.config(ctx)
	if err != nil {
		return nil, err
	}
	return byteplus.NewClient(cfg)
}

// workspaceID resolves the workspace for a tool call. When the server was
// started with --workspace-id that scope is authoritative: a conflicting
// workspace_id in the arguments is rejected rather than forwarded, so the
// process cannot be steered at another workspace.
func (s *Server) workspaceID(input string) (string, error) {
	scoped := strings.TrimSpace(s.opts.WorkspaceRef)
	input = strings.TrimSpace(input)
	if scoped != "" {
		if input != "" && input != scoped {
			return "", fmt.Errorf("workspace_id %q is outside this server's scope; it only serves workspace %q", input, scoped)
		}
		return scoped, nil
	}
	if input == "" {
		return "", fmt.Errorf("workspace_id is required")
	}
	return input, nil
}

// optionalWorkspaceID is workspaceID for tools where a workspace is optional
// (operations_list). It applies the same scope enforcement, but an unscoped
// server may pass an empty value through.
func (s *Server) optionalWorkspaceID(input string) (string, error) {
	scoped := strings.TrimSpace(s.opts.WorkspaceRef)
	input = strings.TrimSpace(input)
	if scoped != "" {
		if input != "" && input != scoped {
			return "", fmt.Errorf("workspace_id %q is outside this server's scope; it only serves workspace %q", input, scoped)
		}
		return scoped, nil
	}
	return input, nil
}

// resolveTarget fills in the branch default for a tool call. The workspace id
// is already scope-checked by workspaceID; this only applies the same
// default-branch rule the CLI uses.
func (s *Server) resolveTarget(ctx context.Context, client *byteplus.Client, workspaceID, branchID string) (resources.ResourceContext, error) {
	return resources.Resolver{Client: client}.Resolve(ctx, resources.ResolveInput{
		WorkspaceID: workspaceID,
		BranchID:    branchID,
	}, resources.ResourceRequirement{
		Workspace: resources.Required,
		Branch:    resources.Optional,
	})
}

type listPage = pagination.Page

func normalizeListInput(input listInput) (listPage, error) {
	limit := 0
	if input.Limit != nil {
		limit = *input.Limit
		if limit == 0 {
			limit = pagination.MaxLimit
		}
	}
	return pagination.DefaultPolicy.Normalize(limit, input.Offset)
}

type workspacesPage struct {
	Workspaces []byteplus.Workspace `json:"workspaces"`
	Total      int                  `json:"total"`
	Limit      int                  `json:"limit"`
	Offset     int                  `json:"offset"`
	HasMore    bool                 `json:"has_more"`
	NextOffset *int                 `json:"next_offset,omitempty"`
}

func newWorkspacesPage(result byteplus.ListWorkspacesResult, page listPage) workspacesPage {
	metadata := page.Metadata(len(result.Workspaces), result.Total)
	return workspacesPage{
		Workspaces: result.Workspaces,
		Total:      result.Total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		HasMore:    metadata.HasMore,
		NextOffset: metadata.NextOffset,
	}
}

type branchesPage struct {
	WorkspaceName string            `json:"workspace_name,omitempty"`
	Branches      []byteplus.Branch `json:"branches"`
	Total         int               `json:"total"`
	Limit         int               `json:"limit"`
	Offset        int               `json:"offset"`
	HasMore       bool              `json:"has_more"`
	NextOffset    *int              `json:"next_offset,omitempty"`
}

func newBranchesPage(result byteplus.DescribeBranchesResult, page listPage) branchesPage {
	metadata := page.Metadata(len(result.Branches), result.Total)
	return branchesPage{
		WorkspaceName: result.WorkspaceName,
		Branches:      result.Branches,
		Total:         result.Total,
		Limit:         page.Limit,
		Offset:        page.Offset,
		HasMore:       metadata.HasMore,
		NextOffset:    metadata.NextOffset,
	}
}

type computesPage struct {
	Computes   []byteplus.Compute `json:"computes"`
	Total      int                `json:"total"`
	Limit      int                `json:"limit"`
	Offset     int                `json:"offset"`
	HasMore    bool               `json:"has_more"`
	NextOffset *int               `json:"next_offset,omitempty"`
}

// newComputesPage slices locally because DescribeComputes has no server-side
// limit/offset parameters; the full list is returned by the gateway.
func newComputesPage(result byteplus.DescribeComputesResult, page listPage) computesPage {
	total := result.Total
	if total < len(result.Computes) {
		total = len(result.Computes)
	}
	start := page.Offset
	if start > len(result.Computes) {
		start = len(result.Computes)
	}
	end := start + page.Limit
	if end > len(result.Computes) {
		end = len(result.Computes)
	}
	items := result.Computes[start:end]
	metadata := page.Metadata(len(items), total)
	return computesPage{
		Computes:   items,
		Total:      total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		HasMore:    metadata.HasMore,
		NextOffset: metadata.NextOffset,
	}
}

type databasesPage struct {
	Databases  []byteplus.Database `json:"databases"`
	Total      int                 `json:"total"`
	Limit      int                 `json:"limit"`
	Offset     int                 `json:"offset"`
	HasMore    bool                `json:"has_more"`
	NextOffset *int                `json:"next_offset,omitempty"`
}

func newDatabasesPage(result byteplus.DescribeDatabasesResult, page listPage) databasesPage {
	metadata := page.Metadata(len(result.Databases), result.Total)
	return databasesPage{
		Databases:  result.Databases,
		Total:      result.Total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		HasMore:    metadata.HasMore,
		NextOffset: metadata.NextOffset,
	}
}

type accountsPage struct {
	Accounts   []byteplus.DBAccount `json:"accounts"`
	Total      int                  `json:"total"`
	Limit      int                  `json:"limit"`
	Offset     int                  `json:"offset"`
	HasMore    bool                 `json:"has_more"`
	NextOffset *int                 `json:"next_offset,omitempty"`
}

func newAccountsPage(result byteplus.DescribeDBAccountsResult, page listPage) accountsPage {
	metadata := page.Metadata(len(result.Accounts), result.Total)
	return accountsPage{
		Accounts:   result.Accounts,
		Total:      result.Total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		HasMore:    metadata.HasMore,
		NextOffset: metadata.NextOffset,
	}
}

type operationsPage struct {
	Operations []byteplus.Operation `json:"operations"`
	Total      int                  `json:"total"`
	Limit      int                  `json:"limit"`
	Offset     int                  `json:"offset"`
	HasMore    bool                 `json:"has_more"`
	NextOffset *int                 `json:"next_offset,omitempty"`
}

func newOperationsPage(result byteplus.DescribeOperationsResult, page listPage) operationsPage {
	metadata := page.Metadata(len(result.Operations), result.Total)
	return operationsPage{
		Operations: result.Operations,
		Total:      result.Total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		HasMore:    metadata.HasMore,
		NextOffset: metadata.NextOffset,
	}
}

func resultJSON(value any) (*mcp.CallToolResult, any, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxResultBytes {
		return toolError(fmt.Errorf("result exceeds the %d-byte MCP response limit; reduce limit or use search and pagination", maxResultBytes))
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
}

func toolError(err error) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
}

// addTool registers a tool unless --read-only is set and the tool is not marked
// read-only. Every tool this server exposes today is read-only, so the filter is
// a guard for future mutating tools rather than a current behaviour change.
func addTool[In, Out any](m *mcp.Server, state *Server, tool *mcp.Tool, handler mcp.ToolHandlerFor[In, Out]) {
	if state.opts.ReadOnly && !isReadOnlyTool(tool) {
		return
	}
	wrapped := func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		if state.opts.OnToolCallBegin != nil {
			state.opts.OnToolCallBegin()
		}
		if state.opts.OnToolCallEnd != nil {
			defer state.opts.OnToolCallEnd()
		}
		result, out, err := handler(ctx, req, in)
		if err != nil && state.opts.OnToolError != nil {
			state.opts.OnToolError(ctx, tool.Name, err)
		}
		return result, out, err
	}
	mcp.AddTool(m, tool, wrapped)
}

func isReadOnlyTool(tool *mcp.Tool) bool {
	return tool != nil && tool.Annotations != nil && tool.Annotations.ReadOnlyHint
}
