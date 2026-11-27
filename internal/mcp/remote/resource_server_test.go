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
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newTestRS(store Store, signin SigninProvider) ResourceServer {
	return NewResourceServer(HTTPOptions{
		PublicURL:  "https://mcp.example/mcp",
		Issuer:     "https://mcp.example",
		OAuthStore: store,
		Signin:     signin,
	})
}

func saveTestToken(t *testing.T, store Store, access, signin string) *Token {
	t.Helper()
	token := &Token{
		AccessToken: access, SigninToken: signin, ClientID: "client",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	require.NoError(t, store.SaveToken(context.Background(), token, "refresh", token.ExpiresAt))
	return token
}

func TestBearerTokenParsing(t *testing.T) {
	request := func(header string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if header != "" {
			r.Header.Set("Authorization", header)
		}
		return r
	}

	raw, ok := bearerToken(request("Bearer abc123"))
	require.True(t, ok)
	require.Equal(t, "abc123", raw)

	for _, header := range []string{"", "abc123", "Bearer", "Bearer ", "Bearer a b", "Bearer \t"} {
		_, ok := bearerToken(request(header))
		require.False(t, ok, header)
	}
}

func TestResourceServerChallengesMissingToken(t *testing.T) {
	server := newTestRS(NewMemoryStore(), fakeSignin{})
	recorder := httptest.NewRecorder()
	server.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run without a token")
	})).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/mcp", nil))

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	require.Contains(t, recorder.Header().Get("WWW-Authenticate"),
		`resource_metadata="https://mcp.example/.well-known/oauth-protected-resource/mcp"`)
}

func TestResourceServerRejectsUnknownToken(t *testing.T) {
	server := newTestRS(NewMemoryStore(), fakeSignin{})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	request.Header.Set("Authorization", "Bearer nope")
	server.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run for an unknown token")
	})).ServeHTTP(recorder, request)

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestResourceServerInjectsCredentials(t *testing.T) {
	store := NewMemoryStore()
	saveTestToken(t, store, "mcp-access", "signin-access")
	server := newTestRS(store, &countingSignin{})

	var received *STSCredentials
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	request.Header.Set("Authorization", "Bearer mcp-access")
	server.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		received = STSCredentialsFromContext(r.Context())
	})).ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.NotNil(t, received)
	require.Equal(t, "ak", received.AccessKeyID)
}

func TestResourceServerMetadata(t *testing.T) {
	server := newTestRS(NewMemoryStore(), fakeSignin{})
	recorder := httptest.NewRecorder()
	server.Metadata(recorder, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil))

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	require.Contains(t, body, `"resource":"https://mcp.example/mcp"`)
	require.Contains(t, body, `"authorization_servers":["https://mcp.example"]`)

	recorder = httptest.NewRecorder()
	server.Metadata(recorder, httptest.NewRequest(http.MethodPost, "/.well-known/oauth-protected-resource/mcp", nil))
	require.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
}

func TestResourceServerScopeValidation(t *testing.T) {
	store := NewMemoryStore()
	saveTestToken(t, store, "mcp-access", "signin-access")
	opts := HTTPOptions{
		PublicURL: "https://mcp.example/mcp", Issuer: "https://mcp.example",
		OAuthStore: store, Signin: &countingSignin{},
		Resources: BytePlusResourceResolver{WorkspaceRef: "ws-allowed"},
	}
	server := NewResourceServer(opts)

	call := func(workspaceID string) int {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/mcp?workspace_id="+workspaceID, nil)
		request.Header.Set("Authorization", "Bearer mcp-access")
		server.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(recorder, request)
		return recorder.Code
	}

	require.Equal(t, http.StatusOK, call("ws-allowed"))
	require.Equal(t, http.StatusForbidden, call("ws-other"))
}
