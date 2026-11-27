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
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/common"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/pagination"
)

func TestNormalizeListInput(t *testing.T) {
	zero := 0
	tests := []struct {
		name    string
		input   listInput
		want    listPage
		wantErr string
	}{
		{name: "defaults", want: listPage{Limit: pagination.DefaultLimit}},
		{name: "custom page", input: listInput{Limit: intPtr(50), Offset: 100}, want: listPage{Limit: 50, Offset: 100}},
		{name: "explicit zero is maximum", input: listInput{Limit: &zero}, want: listPage{Limit: pagination.MaxLimit}},
		{name: "limit too small", input: listInput{Limit: intPtr(-1)}, wantErr: "limit must be between"},
		{name: "limit too large", input: listInput{Limit: intPtr(pagination.MaxLimit + 1)}, wantErr: "limit must be between"},
		{name: "offset negative", input: listInput{Offset: -1}, wantErr: "offset must be between"},
		{name: "offset too large", input: listInput{Offset: pagination.MaxOffset + 1}, wantErr: "offset must be between"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeListInput(test.input)
			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}

func intPtr(value int) *int {
	return &value
}

func TestResultJSONRejectsOversizedResponse(t *testing.T) {
	result, _, err := resultJSON(strings.Repeat("x", maxResultBytes))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, result.Content[0].(*mcp.TextContent).Text, "response limit")
}

func TestWorkspacesPageIncludesPaginationMetadata(t *testing.T) {
	page := newWorkspacesPage(byteplus.ListWorkspacesResult{
		Total:      3,
		Workspaces: []byteplus.Workspace{{WorkspaceID: "ws-1"}, {WorkspaceID: "ws-2"}},
	}, listPage{Limit: 2, Offset: 0})

	require.Equal(t, 3, page.Total)
	require.True(t, page.HasMore)
	require.NotNil(t, page.NextOffset)
	require.Equal(t, 2, *page.NextOffset)
}

func TestNewComputesPageSlicesLocally(t *testing.T) {
	result := byteplus.DescribeComputesResult{
		Total:    5,
		Computes: []byteplus.Compute{{ComputeID: "c1"}, {ComputeID: "c2"}, {ComputeID: "c3"}, {ComputeID: "c4"}, {ComputeID: "c5"}},
	}
	first := newComputesPage(result, listPage{Limit: 2, Offset: 0})
	require.Len(t, first.Computes, 2)
	require.Equal(t, 5, first.Total)
	require.True(t, first.HasMore)
	require.Equal(t, 2, *first.NextOffset)

	last := newComputesPage(result, listPage{Limit: 2, Offset: 4})
	require.Len(t, last.Computes, 1)
	require.False(t, last.HasMore)
	require.Nil(t, last.NextOffset)

	beyond := newComputesPage(result, listPage{Limit: 2, Offset: 99})
	require.Empty(t, beyond.Computes)
	require.False(t, beyond.HasMore)
}

func TestNewComputesPageReportsTotalFromItemsWhenLarger(t *testing.T) {
	result := byteplus.DescribeComputesResult{
		Total:    1,
		Computes: []byteplus.Compute{{ComputeID: "c1"}, {ComputeID: "c2"}},
	}
	page := newComputesPage(result, listPage{Limit: 10, Offset: 0})
	require.Equal(t, 2, page.Total)
	require.False(t, page.HasMore)
}

func TestNewDatabasesAndAccountsPagesIncludeMetadata(t *testing.T) {
	databases := newDatabasesPage(byteplus.DescribeDatabasesResult{
		Total:     3,
		Databases: []byteplus.Database{{DatabaseName: "a"}, {DatabaseName: "b"}},
	}, listPage{Limit: 2, Offset: 0})
	require.Equal(t, 3, databases.Total)
	require.True(t, databases.HasMore)
	require.Equal(t, 2, *databases.NextOffset)

	accounts := newAccountsPage(byteplus.DescribeDBAccountsResult{
		Total:    1,
		Accounts: []byteplus.DBAccount{{AccountName: "user_admin"}},
	}, listPage{Limit: 10, Offset: 0})
	require.Equal(t, 1, accounts.Total)
	require.False(t, accounts.HasMore)
	require.Nil(t, accounts.NextOffset)
}

func TestNewOperationsPageIncludesMetadata(t *testing.T) {
	page := newOperationsPage(byteplus.DescribeOperationsResult{
		Total:      55,
		Operations: []byteplus.Operation{{OperationID: "op-1"}},
	}, listPage{Limit: 1, Offset: 0})
	require.Equal(t, 55, page.Total)
	require.True(t, page.HasMore)
	require.Equal(t, 1, *page.NextOffset)
}

func TestAllToolsAreAnnotatedReadOnly(t *testing.T) {
	m := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	state, err := New(Options{WorkspaceRef: "ws-test", Provider: byteplus.ProviderBytePlus})
	require.NoError(t, err)
	state.register(m)

	tools := listTools(t, m)
	require.NotEmpty(t, tools)
	for _, tool := range tools {
		require.NotNil(t, tool.Annotations, "tool %s has no annotations", tool.Name)
		require.True(t, tool.Annotations.ReadOnlyHint, "tool %s is not marked read-only", tool.Name)
		require.NotEmpty(t, tool.Title, "tool %s has no title", tool.Name)
	}
}

func TestReadOnlyOptionFiltersMutatingTools(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		m := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
		state, err := New(Options{ReadOnly: readOnly, Provider: byteplus.ProviderBytePlus})
		require.NoError(t, err)

		addTool(m, state, &mcp.Tool{
			Name:        "read_tool",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		}, func(context.Context, *mcp.CallToolRequest, emptyInput) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		})
		addTool(m, state, &mcp.Tool{Name: "write_tool"}, func(context.Context, *mcp.CallToolRequest, emptyInput) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		})

		names := toolNames(t, m)
		require.Contains(t, names, "read_tool")
		if readOnly {
			require.NotContains(t, names, "write_tool", "--read-only must hide mutating tools")
		} else {
			require.Contains(t, names, "write_tool")
		}
	}
}

func TestWorkspaceIDEnforcesServerScope(t *testing.T) {
	scoped, err := New(Options{WorkspaceRef: "ws-scoped"})
	require.NoError(t, err)

	// Omitting the argument uses the server scope.
	got, err := scoped.workspaceID("")
	require.NoError(t, err)
	require.Equal(t, "ws-scoped", got)

	// Repeating the scoped ID is allowed.
	got, err = scoped.workspaceID("ws-scoped")
	require.NoError(t, err)
	require.Equal(t, "ws-scoped", got)

	// A different workspace is rejected instead of being forwarded.
	_, err = scoped.workspaceID("ws-other")
	require.ErrorContains(t, err, "outside this server's scope")

	// An unscoped server still requires an explicit workspace.
	unscoped, err := New(Options{})
	require.NoError(t, err)
	_, err = unscoped.workspaceID("")
	require.ErrorContains(t, err, "workspace_id is required")
	got, err = unscoped.workspaceID("ws-any")
	require.NoError(t, err)
	require.Equal(t, "ws-any", got)
}

func TestOptionalWorkspaceIDEnforcesServerScope(t *testing.T) {
	scoped, err := New(Options{WorkspaceRef: "ws-scoped"})
	require.NoError(t, err)
	got, err := scoped.optionalWorkspaceID("")
	require.NoError(t, err)
	require.Equal(t, "ws-scoped", got)

	_, err = scoped.optionalWorkspaceID("ws-other")
	require.ErrorContains(t, err, "outside this server's scope")

	unscoped, err := New(Options{})
	require.NoError(t, err)
	got, err = unscoped.optionalWorkspaceID("")
	require.NoError(t, err)
	require.Empty(t, got)
}

// TestScopedServerRejectsForeignWorkspaceOverProtocol drives the check through a
// real tools/call so the enforcement cannot be bypassed by argument wiring.
func TestScopedServerRejectsForeignWorkspaceOverProtocol(t *testing.T) {
	m := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	state, err := New(Options{WorkspaceRef: "ws-scoped", Provider: byteplus.ProviderBytePlus})
	require.NoError(t, err)
	registerCommonTools(m, state)

	session := connect(t, m)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "workspace_get",
		Arguments: map[string]any{"workspace_id": "ws-other"},
	})
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, result.Content[0].(*mcp.TextContent).Text, "outside this server's scope")
}

// TestConfigPrefersRequestCredentials guards the transport bridge: hosted STS
// credentials must win over any local AK/SK or profile on the machine.
func TestConfigPrefersRequestCredentials(t *testing.T) {
	t.Setenv("BYTEPLUS_ACCESS_KEY", "local-ak")
	t.Setenv("BYTEPLUS_SECRET_KEY", "local-sk")

	state, err := New(Options{Provider: byteplus.ProviderBytePlus, ServiceCode: "aidap"})
	require.NoError(t, err)

	ctx := common.WithRequestCredentials(context.Background(), common.RequestCredentials{
		AccessKeyID: "sts-ak", SecretAccessKey: "sts-sk", SessionToken: "sts-token",
	})
	cfg, err := state.config(ctx)
	require.NoError(t, err)
	require.Equal(t, "sts-ak", cfg.AccessKeyID)
	require.Equal(t, "sts-sk", cfg.SecretAccessKey)
	require.Equal(t, "sts-token", cfg.SessionToken)
	require.Equal(t, "aidap", cfg.CallerService)
	require.Equal(t, byteplus.DefaultRegion, cfg.Region)

	// Without request credentials the local resolution applies.
	local, err := state.config(context.Background())
	require.NoError(t, err)
	require.Equal(t, "local-ak", local.AccessKeyID)
	require.Empty(t, local.CallerService)
}

func TestRegisterToolsRejectsUnknownProvider(t *testing.T) {
	m := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	require.Error(t, RegisterTools(m, Options{Provider: byteplus.Provider("nope")}))
}

func listTools(t *testing.T, m *mcp.Server) []*mcp.Tool {
	t.Helper()
	session := connect(t, m)
	result, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	return result.Tools
}

func toolNames(t *testing.T, m *mcp.Server) []string {
	t.Helper()
	listed := listTools(t, m)
	names := make([]string, 0, len(listed))
	for _, tool := range listed {
		names = append(names, tool.Name)
	}
	return names
}
