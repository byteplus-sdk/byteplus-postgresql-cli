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

package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogEventUsesUnifiedEnvelopeAndRedactsByConstruction(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	ctx := withRequestLogContext(context.Background(), logger)
	ctx = withAuthFlowID(ctx, "flow-123")
	logEvent(ctx, "oauth", "authorize", "signin_redirect", "success", map[string]any{
		"client_id_hash": "client-hash",
		"token_hash":     fingerprint("secret-token"),
	})

	var record map[string]any
	require.NoError(t, json.Unmarshal(output.Bytes(), &record))
	require.Equal(t, "mcp_event", record["event"])
	require.Equal(t, "oauth", record["component"])
	require.Equal(t, "authorize", record["operation"])
	require.Equal(t, "signin_redirect", record["stage"])
	require.Equal(t, "success", record["status"])
	require.Equal(t, "flow-123", record["auth_flow_id"])
	require.NotContains(t, output.String(), "secret-token")
	require.True(t, strings.Contains(output.String(), "request_id"))
}

func TestErrorKindClassifiesNetworkFailures(t *testing.T) {
	require.Equal(t, "timeout", errorKind(context.DeadlineExceeded))
	require.Equal(t, "canceled", errorKind(context.Canceled))
	require.Equal(t, "dns", errorKind(&net.DNSError{Err: "no such host", Name: "signin.example.com"}))
	require.Equal(t, "network", errorKind(&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}))
	require.Equal(t, "other", errorKind(errors.New("boom")))
	require.Equal(t, "", errorKind(nil))
}

func TestErrorDetailRedactsQueryStrings(t *testing.T) {
	err := errors.New(`Get "http://10.0.0.5:8000/signin/oauth/callback?code=secret&state=secret": context deadline exceeded`)
	require.Equal(t,
		`Get "http://10.0.0.5:8000/signin/oauth/callback?<redacted>": context deadline exceeded`,
		errorDetail(err))
}

func TestNewRequestIDIsUnique(t *testing.T) {
	first, second := newRequestID(), newRequestID()
	require.NotEmpty(t, first)
	require.NotEqual(t, first, second)
}
