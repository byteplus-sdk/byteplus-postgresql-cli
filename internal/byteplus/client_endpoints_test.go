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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/byteplus-sdk/byteplus-go-sdk-v2/byteplus/endpoints"
	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/iam20210801"
	"github.com/stretchr/testify/require"
)

// ListProjects runs on an IAM host, not on the configured AIDAP gateway.
// Non-public environments must supply their IAM endpoint explicitly rather
// than relying on hostname inference.
func TestIAMClientDoesNotReuseTheAIDAPGatewayEndpoint(t *testing.T) {
	aidapEndpoint := "https://control-plane.test.invalid"
	wantIAM, err := endpoints.NewStandardEndpointResolver().EndpointFor(iam20210801.ServiceName, DefaultRegion)
	require.NoError(t, err)

	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        aidapEndpoint,
	})
	require.NoError(t, err)

	require.Equal(t, aidapEndpoint, client.aidap.ClientInfo.Endpoint)
	require.Equal(t, wantIAM.URL, strings.TrimPrefix(client.iam.ClientInfo.Endpoint, "https://"))
}

func TestServiceClientsUseExplicitEndpoints(t *testing.T) {
	aidapEndpoint := "https://control-plane.test.invalid"
	iamEndpoint := "https://identity.test.invalid"
	vpcEndpoint := "https://network.test.invalid"
	stsEndpoint := "https://token.test.invalid"
	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        aidapEndpoint,
		IAMEndpoint:     iamEndpoint,
		VPCEndpoint:     vpcEndpoint,
		STSEndpoint:     stsEndpoint,
	})
	require.NoError(t, err)

	require.Equal(t, aidapEndpoint, client.aidap.ClientInfo.Endpoint)
	require.Equal(t, iamEndpoint, client.iam.ClientInfo.Endpoint)
	require.Equal(t, vpcEndpoint, client.vpc.ClientInfo.Endpoint)
	require.Equal(t, stsEndpoint, client.sts.ClientInfo.Endpoint)
}

// A loopback endpoint applies to IAM so tests can emulate all services with a
// single local server.
func TestIAMClientHonoursLoopbackEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"req-1"},"Result":{}}`))
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	require.NoError(t, err)

	require.Equal(t, server.URL, client.iam.ClientInfo.Endpoint)
}

func TestIAMClientSendsRequestSourceHeader(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get(HeaderFrom)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"req-1"},"Result":{"Projects":[],"Total":0}}`))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { SetRequestSource(RequestSourceCLI) })

	SetRequestSource(RequestSourceMCP)
	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	require.NoError(t, err)

	_, err = client.ListProjects(t.Context(), 10, 0, "")
	require.NoError(t, err)
	require.Equal(t, RequestSourceMCP, got)
	require.True(t, strings.HasPrefix(server.URL, "http://"))
}
