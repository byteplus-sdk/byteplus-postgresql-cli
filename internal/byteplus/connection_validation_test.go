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

package byteplus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestResolveConnectionRejectsMissingExplicitDatabase(t *testing.T) {
	var connectionCalls int32
	server := connectionValidationServer(t, &connectionCalls)

	client, err := NewClient(Config{
		AccessKeyID:     "test-ak",
		SecretAccessKey: "test-sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.ResolveConnection(context.Background(), ResolveConnectionParams{
		WorkspaceID:  "ws-1",
		BranchID:     "br-1",
		ComputeID:    "cp-1",
		DatabaseName: "missing",
		AccountName:  "user_admin",
	})
	if err == nil {
		t.Fatal("ResolveConnection accepted a database that does not exist")
	}
	for _, want := range []string{`database "missing" not found`, "available: db-00, db-01", "db-10"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %q, want %q", err, want)
		}
	}
	if got := atomic.LoadInt32(&connectionCalls); got != 0 {
		t.Fatalf("DescribeDBAccountConnection calls = %d, want 0", got)
	}
}

func TestResolveConnectionFindsExplicitDatabaseOnLaterPage(t *testing.T) {
	var connectionCalls int32
	server := connectionValidationServer(t, &connectionCalls)

	client, err := NewClient(Config{
		AccessKeyID:     "test-ak",
		SecretAccessKey: "test-sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := client.ResolveConnection(context.Background(), ResolveConnectionParams{
		WorkspaceID:  "ws-1",
		BranchID:     "br-1",
		ComputeID:    "cp-1",
		DatabaseName: "db-10",
		AccountName:  "user_admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.DatabaseName != "db-10" {
		t.Fatalf("database = %q, want db-10", result.DatabaseName)
	}
	if got := atomic.LoadInt32(&connectionCalls); got != 1 {
		t.Fatalf("DescribeDBAccountConnection calls = %d, want 1", got)
	}
}

func connectionValidationServer(t *testing.T, connectionCalls *int32) *httptest.Server {
	t.Helper()
	databases := make([]Database, 0, 11)
	for index := 0; index < 11; index++ {
		databases = append(databases, Database{
			WorkspaceID:   "ws-1",
			BranchID:      "br-1",
			DatabaseName:  fmt.Sprintf("db-%02d", index),
			DatabaseOwner: "user_admin",
		})
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Query().Get("Action") {
		case "DescribeComputes":
			_, _ = writer.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Computes":[{"ComputeId":"cp-1","BranchId":"br-1","ServiceType":"Database"}],"Total":1}}`))
		case "DescribeDatabases":
			var body struct {
				Limit  int `json:"Limit"`
				Offset int `json:"Offset"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			end := body.Offset + body.Limit
			if end > len(databases) {
				end = len(databases)
			}
			page := databases[body.Offset:end]
			data, err := json.Marshal(page)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = fmt.Fprintf(writer, `{"ResponseMetadata":{"RequestId":"r"},"Result":{"Databases":%s,"Total":%d}}`, data, len(databases))
		case "DescribeWorkspaceDetail":
			_, _ = writer.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Workspace":{"WorkspaceId":"ws-1","ProjectName":"project"}}}`))
		case "DescribeWorkspaceEndpoint":
			_, _ = writer.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Endpoints":[{"Addresses":[{"AddressId":"addr-1","AddressType":"Public"}]}]}}`))
		case "DescribeDBAccountConnection":
			atomic.AddInt32(connectionCalls, 1)
			_, _ = writer.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"WorkspaceId":"ws-1","BranchId":"br-1","ComputeId":"cp-1","AccountName":"user_admin","DatabaseName":"db-10","ConnectionUrl":"postgresql://user_admin:secret@host/db-10"}}`))
		default:
			t.Fatalf("unexpected action %q", request.URL.Query().Get("Action"))
		}
	}))
	t.Cleanup(server.Close)
	return server
}
