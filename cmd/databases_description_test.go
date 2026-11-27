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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// warnDescriptionDropped only fires when a description was requested but the
// resource came back without one. The gateway drops the field, so a silent
// success would leave the caller believing the description was stored.
func TestWarnDescriptionDropped(t *testing.T) {
	tests := []struct {
		name      string
		requested string
		actual    string
		want      bool
	}{
		{name: "dropped", requested: "QA 测试库", actual: "", want: true},
		{name: "kept", requested: "QA 测试库", actual: "QA 测试库", want: false},
		{name: "not requested", requested: "", actual: "", want: false},
		{name: "not requested but present", requested: "", actual: "server-set", want: false},
		{name: "blank request", requested: "   ", actual: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			var stderr strings.Builder
			cmd.SetErr(&stderr)
			warnDescriptionDropped(cmd, tt.requested, tt.actual, "database")
			got := stderr.Len() > 0
			if got != tt.want {
				t.Fatalf("warned = %v, want %v (stderr=%q)", got, tt.want, stderr.String())
			}
			if tt.want && !strings.Contains(stderr.String(), "description was not saved") {
				t.Fatalf("warning should explain the description was dropped, got %q", stderr.String())
			}
			if tt.want && !strings.Contains(stderr.String(), "database") {
				t.Fatalf("warning should name the resource kind, got %q", stderr.String())
			}
		})
	}
}

// createDatabaseServer answers CreateDatabase/DescribeDBAccounts and returns a
// database without a description, matching the live gateway.
func createDatabaseServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("Action") {
		case "DescribeDBAccounts":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Accounts":[
				{"AccountName":"user_admin","AccountDesc":""}],"Total":1}}`))
		case "DescribeWorkspaces":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Workspaces":[
				{"WorkspaceId":"ws-1","WorkspaceName":"qa","WorkspaceStatus":"Running"}],"Total":1}}`))
		case "DescribeBranches":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Branches":[
				{"BranchId":"br-1","BranchName":"main","Default":true}],"Total":1}}`))
		case "CreateDatabase":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Database":{
				"WorkspaceId":"ws-1","BranchId":"br-1","DatabaseName":"qa_db","DatabaseOwner":"user_admin","DatabaseDesc":""}}}`))
		default:
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{}}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestDatabasesCreateWarnsWhenDescriptionIsDropped(t *testing.T) {
	server := createDatabaseServer(t)
	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	root := newRootCmd()
	var stderr strings.Builder
	root.SetOut(io.Discard)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(""))
	root.SetArgs([]string{
		"--config-dir", t.TempDir(),
		"databases", "create",
		"--workspace-id", "ws-1", "--branch-id", "br-1",
		"--name", "qa_db", "--description", "QA 测试库",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("databases create: %v", err)
	}
	if !strings.Contains(stderr.String(), "description was not saved") {
		t.Fatalf("stderr = %q, want a dropped-description warning", stderr.String())
	}
}

func TestDatabasesCreateStaysQuietWithoutDescription(t *testing.T) {
	server := createDatabaseServer(t)
	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	root := newRootCmd()
	var stderr strings.Builder
	root.SetOut(io.Discard)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(""))
	root.SetArgs([]string{
		"--config-dir", t.TempDir(),
		"databases", "create",
		"--workspace-id", "ws-1", "--branch-id", "br-1",
		"--name", "qa_db",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("databases create: %v", err)
	}
	if strings.Contains(stderr.String(), "description") {
		t.Fatalf("stderr = %q, want no description warning when none was requested", stderr.String())
	}
}
