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
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// End-to-end OAuth flow tests for the AuthorizationServer.

func newTestAS(t *testing.T) (*AuthorizationServer, Store) {
	t.Helper()
	store := NewMemoryStore()
	return NewAuthorizationServer(HTTPOptions{
		Issuer: "https://mcp.example", OAuthStore: store, Signin: fakeSignin{},
	}), store
}

func registerTestClient(t *testing.T, auth *AuthorizationServer, redirectURI string) string {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/register",
		strings.NewReader(`{"client_name":"c","redirect_uris":["`+redirectURI+`"]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	auth.Register(recorder, request)
	require.Equal(t, http.StatusCreated, recorder.Code)
	var client Client
	require.NoError(t, decodeBody(recorder, &client))
	return client.ID
}

func authorizeRequest(t *testing.T, auth *AuthorizationServer, clientID, redirectURI, challenge string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	auth.Authorize(recorder, httptest.NewRequest(http.MethodGet, "/authorize?"+url.Values{
		"client_id": {clientID}, "redirect_uri": {redirectURI}, "response_type": {"code"},
		"state": {"client-state"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}.Encode(), nil))
	return recorder
}

func TestAuthorizeRejectsUnknownClient(t *testing.T) {
	auth, _ := newTestAS(t)
	recorder := authorizeRequest(t, auth, "unknown", "https://client.example/cb", "challenge")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Empty(t, recorder.Header().Get("Location"))
}

func TestAuthorizeRejectsUnregisteredRedirectURI(t *testing.T) {
	auth, _ := newTestAS(t)
	clientID := registerTestClient(t, auth, "https://client.example/cb")
	recorder := authorizeRequest(t, auth, clientID, "https://evil.example/cb", "challenge")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Empty(t, recorder.Header().Get("Location"))
}

func TestAuthorizeRequiresPKCEChallenge(t *testing.T) {
	auth, _ := newTestAS(t)
	clientID := registerTestClient(t, auth, "https://client.example/cb")
	recorder := authorizeRequest(t, auth, clientID, "https://client.example/cb", "")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "PKCE S256 is required")
}

func TestAuthorizeRejectsNonS256Method(t *testing.T) {
	auth, _ := newTestAS(t)
	clientID := registerTestClient(t, auth, "https://client.example/cb")
	recorder := httptest.NewRecorder()
	auth.Authorize(recorder, httptest.NewRequest(http.MethodGet, "/authorize?"+url.Values{
		"client_id": {clientID}, "redirect_uri": {"https://client.example/cb"},
		"response_type": {"code"}, "state": {"s"}, "code_challenge": {"plain"},
		"code_challenge_method": {"plain"},
	}.Encode(), nil))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestAuthorizeRedirectsToSigninAndPersistsSession(t *testing.T) {
	auth, store := newTestAS(t)
	clientID := registerTestClient(t, auth, "https://client.example/cb")
	recorder := authorizeRequest(t, auth, clientID, "https://client.example/cb", "challenge")
	require.Equal(t, http.StatusFound, recorder.Code)

	location, err := url.Parse(recorder.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "signin.example", location.Host)
	state := location.Query().Get("state")
	require.NotEmpty(t, state)

	session, ok, err := store.GetSessionByState(context.Background(), state)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "client-state", session.State)
	require.Equal(t, clientID, session.ClientID)
	require.NotEmpty(t, session.SigninVerifier)
}

func TestSigninCallbackRejectsUnknownState(t *testing.T) {
	auth, _ := newTestAS(t)
	recorder := httptest.NewRecorder()
	auth.SigninCallback(recorder, httptest.NewRequest(http.MethodGet, "/signin/oauth/callback?code=x&state=nope", nil))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestSigninCallbackRedirectsWithCodeAndOriginalState(t *testing.T) {
	auth, store := newTestAS(t)
	clientID := registerTestClient(t, auth, "https://client.example/cb")
	authorize := authorizeRequest(t, auth, clientID, "https://client.example/cb", "challenge")
	require.Equal(t, http.StatusFound, authorize.Code)

	signinState := mustQueryParam(t, authorize.Header().Get("Location"), "state")
	recorder := httptest.NewRecorder()
	auth.SigninCallback(recorder, httptest.NewRequest(http.MethodGet,
		"/signin/oauth/callback?"+url.Values{"code": {"signin-code"}, "state": {signinState}}.Encode(), nil))
	require.Equal(t, http.StatusFound, recorder.Code)

	location, err := url.Parse(recorder.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "client.example", location.Host)
	require.NotEmpty(t, location.Query().Get("code"))
	require.Equal(t, "client-state", location.Query().Get("state"))

	// The session must now carry the Signin tokens needed by the token endpoint.
	session, ok, err := store.GetSessionByState(context.Background(), signinState)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "signin-token", session.SigninToken.AccessToken)
}

func TestTokenExchangeRejectsWrongClient(t *testing.T) {
	auth, store := newTestAS(t)
	session := &Session{
		ID: "code-1", ClientID: "client-1", RedirectURI: "https://client.example/cb",
		CodeChallenge: pkceChallenge("verifier"), ExpiresAt: time.Now().Add(time.Minute),
	}
	require.NoError(t, store.SaveSession(context.Background(), session))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(url.Values{
		"grant_type": {"authorization_code"}, "code": {"code-1"}, "code_verifier": {"verifier"},
		"client_id": {"client-2"}, "redirect_uri": {"https://client.example/cb"},
	}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	auth.Token(recorder, request)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "invalid_grant")
}

func TestTokenExchangeRejectsWrongVerifier(t *testing.T) {
	auth, store := newTestAS(t)
	session := &Session{
		ID: "code-1", ClientID: "client-1", RedirectURI: "https://client.example/cb",
		CodeChallenge: pkceChallenge("verifier"), ExpiresAt: time.Now().Add(time.Minute),
	}
	require.NoError(t, store.SaveSession(context.Background(), session))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(url.Values{
		"grant_type": {"authorization_code"}, "code": {"code-1"}, "code_verifier": {"wrong"},
		"client_id": {"client-1"}, "redirect_uri": {"https://client.example/cb"},
	}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	auth.Token(recorder, request)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "invalid_grant")
}

func TestTokenRefreshIsSingleUse(t *testing.T) {
	auth, store := newTestAS(t)
	token := &Token{AccessToken: "access-1", ClientID: "client-1", SigninToken: "signin-1",
		ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, store.SaveToken(context.Background(), token, "refresh-1", token.ExpiresAt))

	refresh := func() *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {"refresh-1"}, "client_id": {"client-1"},
		}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		auth.Token(recorder, request)
		return recorder
	}

	first := refresh()
	require.Equal(t, http.StatusOK, first.Code)
	require.Contains(t, first.Body.String(), "refresh_token")
	second := refresh()
	require.Equal(t, http.StatusBadRequest, second.Code)
}

func TestTokenRejectsUnsupportedGrant(t *testing.T) {
	auth, _ := newTestAS(t)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader("grant_type=password"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	auth.Token(recorder, request)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "unsupported_grant_type")
}

func mustQueryParam(t *testing.T, rawURL, key string) string {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)
	value := parsed.Query().Get(key)
	require.NotEmpty(t, value, key)
	return value
}

func decodeBody(recorder *httptest.ResponseRecorder, target any) error {
	return json.NewDecoder(recorder.Body).Decode(target)
}

func TestOAuthAuthorizationCodeCannotBeReplayed(t *testing.T) {
	store := NewMemoryStore()
	auth := NewAuthorizationServer(HTTPOptions{
		Issuer: "https://mcp.example", OAuthStore: store, Signin: fakeSignin{},
		TokenTTL: time.Hour,
	})
	session := &Session{
		ID: "code-1", FlowID: "flow-1", ClientID: "client-1",
		RedirectURI:   "https://client.example/callback",
		CodeChallenge: pkceChallenge("verifier"), SigninToken: SigninTokens{AccessToken: "signin"},
		ExpiresAt: time.Now().Add(time.Minute),
	}
	require.NoError(t, store.SaveSession(context.Background(), session))

	form := url.Values{"grant_type": {"authorization_code"}, "code": {"code-1"}, "code_verifier": {"verifier"}, "client_id": {"client-1"}, "redirect_uri": {"https://client.example/callback"}}
	first := httptest.NewRecorder()
	firstRequest := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	firstRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	auth.Token(first, firstRequest)
	require.Equal(t, http.StatusOK, first.Code)

	second := httptest.NewRecorder()
	secondRequest := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	secondRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	auth.Token(second, secondRequest)
	require.Equal(t, http.StatusBadRequest, second.Code)
}

func TestRedirectsCarryNoStoreAndNoReferrer(t *testing.T) {
	store := NewMemoryStore()
	auth := NewAuthorizationServer(HTTPOptions{
		Issuer: "https://mcp.example", OAuthStore: store, Signin: fakeSignin{},
	})
	client := &Client{ID: "client-1", RedirectURIs: []string{"https://client.example/callback"}}
	require.NoError(t, store.SaveClient(context.Background(), client))
	authorize := httptest.NewRequest(http.MethodGet, "/authorize?"+url.Values{
		"client_id": {"client-1"}, "redirect_uri": {"https://client.example/callback"},
		"response_type": {"code"}, "state": {"st"}, "code_challenge": {"challenge"},
		"code_challenge_method": {"S256"},
	}.Encode(), nil)
	recorder := httptest.NewRecorder()
	auth.Authorize(recorder, authorize)
	require.Equal(t, http.StatusFound, recorder.Code)
	require.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	require.Equal(t, "no-referrer", recorder.Header().Get("Referrer-Policy"))
}

func TestRegisterRejectsInvalidPayload(t *testing.T) {
	auth, _ := newTestAS(t)
	recorder := httptest.NewRecorder()
	auth.Register(recorder, httptest.NewRequest(http.MethodPost, "/register",
		strings.NewReader(`{"client_name":"no-redirects"}`)))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
}
