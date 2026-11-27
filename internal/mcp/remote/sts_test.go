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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestResourceServerUsesSharedSTSCache(t *testing.T) {
	store := NewMemoryStore()
	token := &Token{
		AccessToken: "mcp-access",
		SigninToken: "signin-access",
		ClientID:    "client",
		ExpiresAt:   time.Now().Add(time.Hour),
	}
	require.NoError(t, store.SaveToken(context.Background(), token, "refresh", token.ExpiresAt))
	signin := &countingSignin{}
	opts := HTTPOptions{
		Issuer:     "https://mcp.example",
		OAuthStore: store,
		Signin:     signin,
	}
	var received *STSCredentials
	handler := NewResourceServer(opts).Middleware(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		received = STSCredentialsFromContext(request.Context())
	}))

	for range 2 {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		request.Header.Set("Authorization", "Bearer mcp-access")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		require.Equal(t, http.StatusOK, recorder.Code)
	}
	require.Equal(t, 1, signin.exchanges)
	require.Equal(t, "ak", received.AccessKeyID)
}

// Signin returns the STS credential as a snake_case JSON blob; without json
// tags the decode silently yields empty credentials.
func TestSTSCredentialsDecodeSigninJSON(t *testing.T) {
	var credentials STSCredentials
	require.NoError(t, json.Unmarshal([]byte(
		`{"access_key_id":"AK","secret_access_key":"SK","session_token":"ST"}`), &credentials))
	require.Equal(t, "AK", credentials.AccessKeyID)
	require.Equal(t, "SK", credentials.SecretAccessKey)
	require.Equal(t, "ST", credentials.SessionToken)
}

// An expired Signin access token must be renewed and retried instead of
// failing the request permanently.
func TestSTSExchangeRefreshesExpiredSigninToken(t *testing.T) {
	store := NewMemoryStore()
	token := &Token{
		AccessToken: "mcp-access", ClientID: "client", RefreshToken: "mcp-refresh",
		SigninToken: "expired-signin", SigninRefreshToken: "signin-refresh",
		SigninExpiresAt: time.Now().Add(-time.Minute),
		ExpiresAt:       time.Now().Add(time.Hour),
	}
	require.NoError(t, store.SaveToken(context.Background(), token, "mcp-refresh", token.ExpiresAt))
	signin := &countingSignin{
		exchangeErr: errors.New("signin token request failed (status 400): invalid_grant expired"),
		refreshed:   SigninTokens{AccessToken: "fresh-signin", RefreshToken: "fresh-refresh", ExpiresAt: time.Now().Add(time.Hour)},
	}
	resolver := newSTSResolver(HTTPOptions{Issuer: "https://mcp.example", OAuthStore: store, Signin: signin})

	credentials, err := resolver.resolve(context.Background(), "mcp-access", token)
	require.NoError(t, err)
	require.Equal(t, "ak", credentials.AccessKeyID)
	require.Equal(t, 1, signin.refreshes)
	require.Equal(t, 2, signin.exchanges)

	stored, ok, err := store.GetToken(context.Background(), "mcp-access")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "fresh-signin", stored.SigninToken)
	require.Equal(t, "fresh-refresh", stored.SigninRefreshToken)

	// Renewing the Signin session must not invalidate the MCP-side refresh token.
	refreshed, ok, err := store.ConsumeRefresh(context.Background(), "mcp-refresh", "client")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "fresh-signin", refreshed.SigninToken)
}

// A live Signin token must not trigger a refresh on an unrelated exchange
// failure, so a transient Signin error does not cost an extra upstream call.
func TestSTSExchangeDoesNotRefreshLiveSigninToken(t *testing.T) {
	store := NewMemoryStore()
	token := &Token{
		AccessToken: "mcp-access", ClientID: "client",
		SigninToken: "live-signin", SigninRefreshToken: "signin-refresh",
		SigninExpiresAt: time.Now().Add(time.Hour),
		ExpiresAt:       time.Now().Add(time.Hour),
	}
	require.NoError(t, store.SaveToken(context.Background(), token, "mcp-refresh", token.ExpiresAt))
	signin := &countingSignin{exchangeErr: errors.New("signin token request failed (status 500): server_error")}
	resolver := newSTSResolver(HTTPOptions{Issuer: "https://mcp.example", OAuthStore: store, Signin: signin})

	_, err := resolver.resolve(context.Background(), "mcp-access", token)
	require.Error(t, err)
	require.Equal(t, 0, signin.refreshes)
	require.Equal(t, 1, signin.exchanges)
}

// A store outage must be classified as a dependency failure so the resource
// server answers 503 instead of a generic 502.
func TestSTSStoreFailureIsDependencyUnavailable(t *testing.T) {
	resolver := newSTSResolver(HTTPOptions{
		Issuer: "https://mcp.example", OAuthStore: failingStore{}, Signin: &countingSignin{},
	})
	_, err := resolver.resolve(context.Background(), "mcp-access", &Token{SigninToken: "signin"})
	require.Error(t, err)
	require.True(t, isDependencyUnavailable(err))
}

// failingStore fails every read so the STS cache path can be exercised.
type failingStore struct{ Store }

func (failingStore) GetSTSCredentials(context.Context, string) (*STSCredentials, bool, error) {
	return nil, false, errors.New("redis unavailable")
}
