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
	"sync/atomic"
	"testing"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// deleteDatabaseServer reports the given databases and counts DropDatabase
// calls, so a test can assert the destructive call never reached the gateway.
func deleteDatabaseServer(t *testing.T, databaseNames []string, dropCalls *int32) *httptest.Server {
	t.Helper()
	items := make([]string, 0, len(databaseNames))
	for _, name := range databaseNames {
		items = append(items, `{"WorkspaceId":"ws-1","BranchId":"br-1","DatabaseName":"`+name+`","DatabaseOwner":"user_admin"}`)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("Action") {
		case "DescribeWorkspaces":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Workspaces":[
				{"WorkspaceId":"ws-1","WorkspaceName":"qa","WorkspaceStatus":"Running"}],"Total":1}}`))
		case "DescribeBranches":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Branches":[
				{"BranchId":"br-1","BranchName":"main","Default":true}],"Total":1}}`))
		case "DescribeDatabases":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Databases":[` +
				strings.Join(items, ",") + `],"Total":` + itoa(len(items)) + `}}`))
		case "DropDatabase":
			atomic.AddInt32(dropCalls, 1)
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{}}`))
		default:
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{}}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func runDatabasesDelete(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := newRootCmd()
	var stderr strings.Builder
	root.SetOut(io.Discard)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(append([]string{"--config-dir", t.TempDir(), "databases", "delete"}, args...))
	err := root.Execute()
	return stderr.String(), err
}

// Deleting a branch's only database leaves the branch unusable, and the gateway
// does not stop it, so the CLI must refuse unless the caller passes --yes.
func TestDatabasesDeleteRefusesLastDatabase(t *testing.T) {
	var drops int32
	server := deleteDatabaseServer(t, []string{"aidb"}, &drops)
	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	_, err := runDatabasesDelete(t, "aidb", "--workspace-id", "ws-1", "--branch-id", "br-1")
	if err == nil {
		t.Fatal("deleting the only database must be refused")
	}
	if !strings.Contains(err.Error(), "only database on this branch") {
		t.Fatalf("error = %q, want it to explain the database is the only one", err)
	}
	if !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("error = %q, want it to name the override flag", err)
	}
	if got := atomic.LoadInt32(&drops); got != 0 {
		t.Fatalf("DropDatabase called %d times, want 0", got)
	}
}

// With --yes the caller has been told about the consequence, so the delete goes
// through and stays scriptable.
func TestDatabasesDeleteAllowsLastDatabaseWithYes(t *testing.T) {
	var drops int32
	server := deleteDatabaseServer(t, []string{"aidb"}, &drops)
	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	if _, err := runDatabasesDelete(t, "aidb", "--workspace-id", "ws-1", "--branch-id", "br-1", "--yes"); err != nil {
		t.Fatalf("databases delete --yes: %v", err)
	}
	if got := atomic.LoadInt32(&drops); got != 1 {
		t.Fatalf("DropDatabase called %d times, want 1", got)
	}
}

// A branch with several databases is unaffected: no extra confirmation beyond
// the normal destructive prompt.
func TestDatabasesDeleteAllowsWhenOthersRemain(t *testing.T) {
	var drops int32
	server := deleteDatabaseServer(t, []string{"aidb", "qa_db"}, &drops)
	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	if _, err := runDatabasesDelete(t, "aidb", "--workspace-id", "ws-1", "--branch-id", "br-1", "--yes"); err != nil {
		t.Fatalf("databases delete with a sibling database: %v", err)
	}
	if got := atomic.LoadInt32(&drops); got != 1 {
		t.Fatalf("DropDatabase called %d times, want 1", got)
	}
}

func TestEnsureNotLastDatabase(t *testing.T) {
	one := byteplus.DescribeDatabasesResult{Databases: []byteplus.Database{{DatabaseName: "aidb"}}, Total: 1}
	two := byteplus.DescribeDatabasesResult{Databases: []byteplus.Database{
		{DatabaseName: "aidb"}, {DatabaseName: "qa_db"},
	}, Total: 2}
	none := byteplus.DescribeDatabasesResult{}

	tests := []struct {
		name      string
		result    byteplus.DescribeDatabasesResult
		target    string
		confirmed bool
		wantErr   bool
	}{
		{name: "only database unconfirmed", result: one, target: "aidb", wantErr: true},
		{name: "only database confirmed", result: one, target: "aidb", confirmed: true, wantErr: false},
		{name: "several databases", result: two, target: "aidb", wantErr: false},
		{name: "no databases reported", result: none, target: "aidb", wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ensureNotLastDatabase(tt.result, tt.target, tt.confirmed)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
