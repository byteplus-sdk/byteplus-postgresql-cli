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
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// capturedRequest records what the SDK actually sent so the hooks can be
// asserted end to end instead of through internals.
type capturedRequest struct {
	header http.Header
	body   map[string]any
}

func newCaptureServer(t *testing.T) (*httptest.Server, *capturedRequest) {
	t.Helper()
	captured := &capturedRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured.header = r.Header.Clone()
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &captured.body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"req-1"},"Result":{}}`))
	}))
	t.Cleanup(server.Close)
	return server, captured
}

func TestCallerServiceIsSentInJSONBody(t *testing.T) {
	server, captured := newCaptureServer(t)

	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
		CallerService:   "aidap",
	})
	require.NoError(t, err)

	require.NoError(t, client.callAIDAPUniversal(t.Context(), "DescribeWorkspaces", &map[string]any{}, &map[string]any{}))
	require.Equal(t, "aidap", captured.body["callerService"])
}

func TestCallerServiceOmittedWhenUnset(t *testing.T) {
	server, captured := newCaptureServer(t)

	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	require.NoError(t, err)

	require.NoError(t, client.callAIDAPUniversal(t.Context(), "DescribeWorkspaces", &map[string]any{}, &map[string]any{}))
	_, present := captured.body["callerService"]
	require.False(t, present)
}

func TestRequestSourceHeaderIsSent(t *testing.T) {
	server, captured := newCaptureServer(t)
	t.Cleanup(func() { SetRequestSource(RequestSourceCLI) })

	SetRequestSource(RequestSourceRemoteMCP)
	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	require.NoError(t, err)

	require.NoError(t, client.callAIDAPUniversal(t.Context(), "DescribeWorkspaces", &map[string]any{}, &map[string]any{}))
	require.Equal(t, RequestSourceRemoteMCP, captured.header.Get(HeaderFrom))
}

func TestSetRequestSourceIgnoresBlank(t *testing.T) {
	original := RequestSource()
	t.Cleanup(func() { SetRequestSource(original) })

	SetRequestSource("  ")
	require.Equal(t, original, RequestSource())
}

func TestRequestSourceVersionHeaderIsSent(t *testing.T) {
	server, captured := newCaptureServer(t)
	t.Cleanup(func() { SetRequestSourceVersion("") })

	SetRequestSourceVersion("0.1.0")
	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	require.NoError(t, err)

	require.NoError(t, client.callAIDAPUniversal(t.Context(), "DescribeWorkspaces", &map[string]any{}, &map[string]any{}))
	require.Equal(t, "0.1.0", captured.header.Get(HeaderFromVersion))
	require.Equal(t, RequestSourceCLI, captured.header.Get(HeaderFrom))
}

func TestSinlarSourceAndUserAgentHeadersAreSent(t *testing.T) {
	server, captured := newCaptureServer(t)
	t.Cleanup(func() { SetRequestSourceVersion("") })

	SetRequestSourceVersion("0.1.0")
	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	require.NoError(t, err)

	require.NoError(t, client.callAIDAPUniversal(t.Context(), "DescribeWorkspaces", &map[string]any{}, &map[string]any{}))
	require.Equal(t, RequestSourceCLI, captured.header.Get(HeaderSinlarSource))
	require.Equal(t, "byteplus-postgresql-cli/0.1.0", captured.header.Get(HeaderUserAgent))
}

// The creation source follows the process role so resources created through the
// hosted Remote MCP are recorded as remote-MCP-created rather than CLI-created.
func TestSinlarSourceFollowsProcessRole(t *testing.T) {
	t.Cleanup(func() { SetRequestSource(RequestSourceCLI) })

	for _, source := range []string{RequestSourceMCP, RequestSourceRemoteMCP} {
		server, captured := newCaptureServer(t)
		SetRequestSource(source)
		client, err := NewClient(Config{
			AccessKeyID:     "ak",
			SecretAccessKey: "sk",
			Region:          DefaultRegion,
			Endpoint:        server.URL,
		})
		require.NoError(t, err)

		require.NoError(t, client.callAIDAPUniversal(t.Context(), "DescribeWorkspaces", &map[string]any{}, &map[string]any{}))
		require.Equal(t, source, captured.header.Get(HeaderSinlarSource))
		require.Equal(t, source, captured.header.Get(HeaderFrom))
	}
}

// X-User-Agent must still identify the CLI when no version was stamped, because
// source builds report "dev" rather than sending an empty header.
func TestUserAgentFallsBackToDevVersion(t *testing.T) {
	t.Cleanup(func() { SetRequestSourceVersion("") })
	SetRequestSourceVersion("")

	require.Equal(t, "byteplus-postgresql-cli/dev", UserAgent())
}

func TestRequestSourceVersionHeaderOmittedWhenUnset(t *testing.T) {
	server, captured := newCaptureServer(t)
	t.Cleanup(func() { SetRequestSourceVersion("") })

	SetRequestSourceVersion("")
	client, err := NewClient(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Region:          DefaultRegion,
		Endpoint:        server.URL,
	})
	require.NoError(t, err)

	require.NoError(t, client.callAIDAPUniversal(t.Context(), "DescribeWorkspaces", &map[string]any{}, &map[string]any{}))
	_, present := captured.header[HeaderFromVersion]
	require.False(t, present)
}

func TestSetRequestSourceVersionTrimsAndClears(t *testing.T) {
	t.Cleanup(func() { SetRequestSourceVersion("") })

	SetRequestSourceVersion("  0.1.0  ")
	require.Equal(t, "0.1.0", RequestSourceVersion())

	SetRequestSourceVersion("  ")
	require.Empty(t, RequestSourceVersion())
}

func TestErrorDetailsAreExtractedFromRequestFailure(t *testing.T) {
	details := BytePlusErrorDetailsFromErr(fakeFailure{})
	require.Equal(t, "req-42", details.RequestID)
	require.Equal(t, "AccessDenied", details.ErrorCode)
	require.Equal(t, "403", details.StatusCode)
	require.Equal(t, "denied", details.Message)
	require.Contains(t, details.String(), "Request ID: req-42")
	require.False(t, details.Empty())
}

// fakeFailure satisfies the SDK's RequestFailure accessors without importing
// the SDK error package.
type fakeFailure struct{}

func (fakeFailure) Error() string     { return "AccessDenied: denied" }
func (fakeFailure) Code() string      { return "AccessDenied" }
func (fakeFailure) Message() string   { return "denied" }
func (fakeFailure) StatusCode() int   { return 403 }
func (fakeFailure) RequestID() string { return "req-42" }
