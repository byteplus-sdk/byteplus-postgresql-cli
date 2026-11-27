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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newNetworkStubClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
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

func TestListVPCsMapsResponse(t *testing.T) {
	var query string
	client := newNetworkStubClient(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"TotalCount":1,"Vpcs":[{"VpcId":"vpc-1","VpcName":"main","AccountId":"2100000000","ProjectName":"default","CidrBlock":"10.0.0.0/16","Status":"Available","IsDefault":true,"SubnetIds":["subnet-1"]}]}}`))
	})

	result, err := client.ListVPCs(context.Background(), ListVPCsParams{VPCName: "main", VPCOwnerID: 2100000000})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalCount != 1 || len(result.VPCs) != 1 {
		t.Fatalf("result = %+v, want one VPC", result)
	}
	vpc := result.VPCs[0]
	if vpc.VpcID != "vpc-1" || vpc.VpcName != "main" || vpc.AccountID != "2100000000" ||
		vpc.CidrBlock != "10.0.0.0/16" || !vpc.IsDefault || len(vpc.SubnetIDs) != 1 {
		t.Fatalf("mapped VPC = %+v", vpc)
	}
	if !strings.Contains(query, "Action=DescribeVpcs") || !strings.Contains(query, "VpcOwnerId=2100000000") {
		t.Fatalf("query = %s", query)
	}
}

func TestListSubnetsMapsResponseAndValidatesVPC(t *testing.T) {
	client := newNetworkStubClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.RawQuery, "Action=DescribeVpcs") {
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Vpcs":[{"VpcId":"vpc-1"}],"TotalCount":1}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"TotalCount":1,"Subnets":[{"SubnetId":"subnet-1","SubnetName":"private","VpcId":"vpc-1","ZoneId":"ap-southeast-1a","CidrBlock":"10.0.1.0/24","Status":"Available","AvailableIpAddressCount":250,"IsDefault":true}]}}`))
	})

	result, err := client.ListSubnets(context.Background(), ListSubnetsParams{VPCID: "vpc-1"})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalCount != 1 || len(result.Subnets) != 1 {
		t.Fatalf("result = %+v, want one subnet", result)
	}
	subnet := result.Subnets[0]
	if subnet.SubnetID != "subnet-1" || subnet.ZoneID != "ap-southeast-1a" ||
		subnet.AvailableIPAddressCount != 250 || !subnet.IsDefault {
		t.Fatalf("mapped subnet = %+v", subnet)
	}
}

func TestListSubnetsRejectsMissingVPC(t *testing.T) {
	client := newNetworkStubClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Vpcs":[],"TotalCount":0}}`))
	})

	_, err := client.ListSubnets(context.Background(), ListSubnetsParams{VPCID: "not-exists"})
	if err == nil || !strings.Contains(err.Error(), "does not exist or is not accessible") {
		t.Fatalf("error = %v, want missing VPC error", err)
	}
}

func TestVPCPageWindowAdaptsOffsetPagination(t *testing.T) {
	tests := []struct {
		name          string
		limit, offset int
		wantPageSize  int64
		wantPage      int64
		wantSkip      int
	}{
		{name: "first page", limit: 10, offset: 0, wantPageSize: 100, wantPage: 1, wantSkip: 0},
		{name: "inside second page", limit: 10, offset: 125, wantPageSize: 100, wantPage: 2, wantSkip: 25},
		{name: "page boundary", limit: 100, offset: 200, wantPageSize: 100, wantPage: 3, wantSkip: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pageSize, page, skip := vpcPageWindow(test.limit, test.offset)
			if pageSize != test.wantPageSize || page != test.wantPage || skip != test.wantSkip {
				t.Fatalf("vpcPageWindow(%d, %d) = %d/%d/%d, want %d/%d/%d",
					test.limit, test.offset, pageSize, page, skip,
					test.wantPageSize, test.wantPage, test.wantSkip)
			}
		})
	}
}

func TestCallerAccountIDMapsResponse(t *testing.T) {
	client := newNetworkStubClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"AccountId":2100000000}}`))
	})

	accountID, err := client.CallerAccountID(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if accountID != "2100000000" {
		t.Fatalf("account id = %q, want 2100000000", accountID)
	}
}
