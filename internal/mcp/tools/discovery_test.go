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
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/diagnose"
)

// listToolNames returns every tool the discovery-side registrations advertise.
func listToolNames(t *testing.T) []string {
	t.Helper()
	m := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	state, err := New(Options{WorkspaceRef: "ws-test", Provider: byteplus.ProviderBytePlus})
	require.NoError(t, err)
	registerCommonTools(m, state)
	registerDiscoveryTools(m, state)
	registerDiagnosticTools(m, state)
	registerInspectTools(m, state)
	registerOverviewTools(m, state)
	return toolNames(t, m)
}

func TestDiscoveryAndDiagnosticToolsAreRegistered(t *testing.T) {
	names := listToolNames(t)
	for _, want := range []string{
		"projects_list", "endpoints_list", "tags_list", "advisors_check",
		"inspect_database", "branches_default", "computes_get", "workspace_overview",
	} {
		require.Contains(t, names, want)
	}
}

func TestInspectDatabaseDescribesItsChecks(t *testing.T) {
	m := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	state, err := New(Options{WorkspaceRef: "ws-test", Provider: byteplus.ProviderBytePlus})
	require.NoError(t, err)
	registerInspectTools(m, state)

	session := connect(t, m)
	tools, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 1)
	description := tools.Tools[0].Description
	// Every diagnostic must be discoverable from the tool description.
	for _, name := range diagnose.InspectCheckNames() {
		require.Contains(t, description, name)
	}
}

func TestInspectCheckLookupRejectsUnknown(t *testing.T) {
	_, ok := diagnose.InspectCheckByName("not-a-check")
	require.False(t, ok)

	check, ok := diagnose.InspectCheckByName("db-stats")
	require.True(t, ok)
	require.Contains(t, check.Query, "pg_database_size")
}

func TestInspectCheckNamesAreStable(t *testing.T) {
	names := diagnose.InspectCheckNames()
	require.Len(t, names, len(diagnose.InspectChecks))
	require.Equal(t, "db-stats", names[0])
	require.Contains(t, names, "blocking")
	require.Contains(t, names, "long-running-queries")
}
