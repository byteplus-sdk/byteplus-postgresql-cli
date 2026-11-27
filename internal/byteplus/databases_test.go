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
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDescribeDBAccountConnectionSendsProjectAndAddress(t *testing.T) {
	var requestBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(body, &requestBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"ResponseMetadata":{"RequestId":"test-request"},
			"Result":{
				"WorkspaceId":"ws-1",
				"BranchId":"br-1",
				"ComputeId":"cp-1",
				"AccountName":"user_admin",
				"DatabaseName":"aidb",
				"ConnectionUrl":"postgresql://user_admin:secret@host/aidb",
				"ConnectionExamples":[{"ConnectionType":"ConnectionString"}]
			}
		}`))
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(Config{
		AccessKeyID:     "test-ak",
		SecretAccessKey: "test-sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := client.DescribeDBAccountConnection(context.Background(), DescribeDBAccountConnectionParams{
		ProjectName:  "gongna",
		WorkspaceID:  "ws-1",
		BranchID:     "br-1",
		ComputeID:    "cp-1",
		AccountName:  "user_admin",
		DatabaseName: "aidb",
		AddressID:    "addr-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ConnectionURL != "postgresql://user_admin:secret@host/aidb" {
		t.Fatalf("connection URL = %q", result.ConnectionURL)
	}
	for key, want := range map[string]string{
		"ProjectName":  "gongna",
		"WorkspaceId":  "ws-1",
		"BranchId":     "br-1",
		"ComputeId":    "cp-1",
		"AccountName":  "user_admin",
		"DatabaseName": "aidb",
		"AddressId":    "addr-1",
	} {
		if got := requestBody[key]; got != want {
			t.Fatalf("request %s = %v, want %q", key, got, want)
		}
	}
}
