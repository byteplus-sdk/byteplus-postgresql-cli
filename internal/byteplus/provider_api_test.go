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
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newAPIStubClient(t *testing.T, status int, response string, requestBody *string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		*requestBody = string(data)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if !strings.Contains(response, `"ResponseMetadata"`) {
			response = `{"ResponseMetadata":{"RequestId":"test-request"},` + strings.TrimPrefix(response, "{")
		}
		_, _ = io.WriteString(w, response)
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
	return client
}

func TestDescribeAccessControlListMapsSuccessfulResponse(t *testing.T) {
	var body string
	client := newAPIStubClient(t, http.StatusOK, `{"Result":{"Total":1,"Datas":[{"AccessControlListName":"office","AclType":"Allow","IPList":["10.0.0.1"]}]}}`, &body)

	result, err := client.DescribeAccessControlList(context.Background(), "ws-1", "office")
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.AccessControlLists) != 1 || result.AccessControlLists[0].IPList[0] != "10.0.0.1" {
		t.Fatalf("unexpected ACL result: %+v", result)
	}
	if !strings.Contains(body, `"WorkspaceId":"ws-1"`) || !strings.Contains(body, `"AccessControlListName":"office"`) {
		t.Fatalf("request body = %s", body)
	}
}

func TestDescribeAccessControlListPreservesGatewayError(t *testing.T) {
	var body string
	client := newAPIStubClient(t, http.StatusBadRequest, `{"ResponseMetadata":{"Error":{"Code":"InvalidWorkspace","Message":"workspace denied"}}}`, &body)

	_, err := client.DescribeAccessControlList(context.Background(), "bad", "")
	if err == nil || !strings.Contains(err.Error(), "failed to describe access control list") {
		t.Fatalf("error = %v, want wrapped gateway error", err)
	}
}

func TestCreateAccessControlListSendsSuccessfulRequest(t *testing.T) {
	var body string
	client := newAPIStubClient(t, http.StatusOK, `{"Result":{}}`, &body)
	if err := client.CreateAccessControlList(context.Background(), AccessControlListParams{
		WorkspaceID: "ws-1", Name: "office", IPList: []string{"10.0.0.1"},
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"AclType":"Allow"`) || !strings.Contains(body, `"IPList":["10.0.0.1"]`) {
		t.Fatalf("request body = %s", body)
	}
}

func TestCreateAccessControlListReturnsGatewayError(t *testing.T) {
	var body string
	client := newAPIStubClient(t, http.StatusForbidden, `{"ResponseMetadata":{"Error":{"Code":"AccessDenied","Message":"denied"}}}`, &body)
	err := client.CreateAccessControlList(context.Background(), AccessControlListParams{WorkspaceID: "ws-1", Name: "office"})
	if err == nil || !strings.Contains(err.Error(), "failed to create access control list") {
		t.Fatalf("error = %v", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Fatal("unexpected context cancellation")
	}
}

func TestDescribeWorkspaceEndpointsMapsSuccessfulResponse(t *testing.T) {
	var body string
	client := newAPIStubClient(t, http.StatusOK, `{"Result":{"Endpoints":[{"EndpointId":"ep-1","EndpointName":"primary","EndpointType":"Proxy","Addresses":[{"AddressType":"Public","AddressDomain":"db.example.com","AddressPort":5432}]}]}}`, &body)

	result, err := client.DescribeWorkspaceEndpoints(context.Background(), DescribeWorkspaceEndpointsParams{
		WorkspaceID: "ws-1", BranchID: "br-1", ComputeID: "co-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Endpoints) != 1 || result.Endpoints[0].EndpointID != "ep-1" {
		t.Fatalf("unexpected endpoint result: %+v", result)
	}
	if !strings.Contains(body, `"WorkspaceId":"ws-1"`) || !strings.Contains(body, `"ComputeId":"co-1"`) {
		t.Fatalf("request body = %s", body)
	}
}

func TestDescribeWorkspaceEndpointsReturnsGatewayError(t *testing.T) {
	var body string
	client := newAPIStubClient(t, http.StatusNotFound, `{"ResponseMetadata":{"Error":{"Code":"NotFound","Message":"missing"}}}`, &body)
	_, err := client.DescribeWorkspaceEndpoints(context.Background(), DescribeWorkspaceEndpointsParams{WorkspaceID: "missing"})
	if err == nil || !strings.Contains(err.Error(), "failed to describe workspace endpoint") {
		t.Fatalf("error = %v", err)
	}
}
