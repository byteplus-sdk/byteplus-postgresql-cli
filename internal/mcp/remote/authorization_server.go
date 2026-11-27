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
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// This file implements the Authorization Server role: dynamic client
// registration, the authorization-code flow, token issuance, and JWKS.

// AuthorizationServer is the AS half of this process. It publishes OAuth
// metadata, registers clients (DCR), runs the authorization-code flow against
// Signin, and issues the access/refresh tokens that ResourceServer validates.
type AuthorizationServer struct {
	issuer     string
	store      Store
	signin     SigninProvider
	tokenTTL   time.Duration
	sessionTTL time.Duration
}

// oauthError is a protocol-level rejection: the HTTP status, the OAuth error
// code returned to the caller, and the category recorded in the audit log.
type oauthError struct {
	status   int
	code     string
	category string
	message  string
}

func (e oauthError) Error() string { return e.message }

var (
	errRegisterInvalid     = oauthError{http.StatusBadRequest, "invalid_request", "invalid_request", "invalid client registration"}
	errRegisterServer      = oauthError{http.StatusInternalServerError, "server_error", "store", "oauth store unavailable"}
	errInvalidClient       = oauthError{http.StatusBadRequest, "invalid_request", "invalid_client_or_redirect", "invalid client or redirect_uri"}
	errPKCERequired        = oauthError{http.StatusBadRequest, "invalid_request", "pkce_required", "PKCE S256 is required"}
	errAuthorizeStore      = oauthError{http.StatusServiceUnavailable, "temporarily_unavailable", "store", "oauth store unavailable"}
	errInvalidRedirectURI  = oauthError{http.StatusBadRequest, "invalid_request", "invalid_redirect_uri", "invalid redirect_uri"}
	errSigninAuthorization = oauthError{http.StatusBadGateway, "server_error", "signin_authorization", "signin authorization failed"}
	errUnknownSigninState  = oauthError{http.StatusBadRequest, "invalid_request", "unknown_signin_state", "unknown signin state"}
	errSigninTokenExchange = oauthError{http.StatusBadGateway, "server_error", "signin_token_exchange", "signin token exchange failed"}
	errInvalidGrant        = oauthError{http.StatusBadRequest, "invalid_grant", "invalid_grant", "invalid_grant"}
	errTokenServer         = oauthError{http.StatusServiceUnavailable, "server_error", "store", "server_error"}
)

// oauthErrorOf maps any error to a protocol rejection, defaulting to a generic
// server error so unexpected failures never leak internals to the client.
func oauthErrorOf(err error) oauthError {
	var rejection oauthError
	if errors.As(err, &rejection) {
		return rejection
	}
	return oauthError{http.StatusInternalServerError, "server_error", "internal", "internal server error"}
}

// reject records a refused step in the audit log and answers with the protocol
// error code, so handlers do not repeat the log-then-write boilerplate.
func reject(ctx context.Context, w http.ResponseWriter, operation, stage string, err error, details map[string]any) {
	logStep(ctx, "oauth", operation, stage, "rejected", err, details)
	rejection := oauthErrorOf(err)
	http.Error(w, rejection.message, rejection.status)
}

// fail is reject for steps that broke rather than refused the request.
func fail(ctx context.Context, w http.ResponseWriter, operation, stage string, err error, details map[string]any) {
	logStep(ctx, "oauth", operation, stage, "error", err, details)
	rejection := oauthErrorOf(err)
	http.Error(w, rejection.message, rejection.status)
}

func logStep(ctx context.Context, component, operation, stage, status string, err error, details map[string]any) {
	fields := map[string]any{"error_category": oauthErrorOf(err).category}
	for key, value := range details {
		fields[key] = value
	}
	logEvent(ctx, component, operation, stage, status, fields)
}

func NewAuthorizationServer(opts HTTPOptions) *AuthorizationServer {
	tokenTTL := opts.TokenTTL
	if tokenTTL <= 0 {
		tokenTTL = time.Hour
	}
	sessionTTL := opts.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = 10 * time.Minute
	}
	return &AuthorizationServer{issuer: strings.TrimRight(opts.Issuer, "/"), store: opts.OAuthStore,
		signin: opts.Signin, tokenTTL: tokenTTL, sessionTTL: sessionTTL}
}

func randomString(size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func writeOAuthJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// secureRedirectHeaders keeps URLs that carry authorization codes or signin
// state out of browser history caches, proxy caches, and Referer headers.
func secureRedirectHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func (a *AuthorizationServer) signinCallbackURL() string {
	return a.issuer + "/signin/oauth/callback"
}

func (a *AuthorizationServer) Metadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeOAuthJSON(w, http.StatusOK, map[string]any{
		"issuer": a.issuer + "/", "authorization_endpoint": a.issuer + "/authorize",
		"token_endpoint": a.issuer + "/token", "registration_endpoint": a.issuer + "/register",
		"jwks_uri": a.issuer + "/oauth/jwks", "response_types_supported": []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
	})
}

func (a *AuthorizationServer) Register(w http.ResponseWriter, r *http.Request) {
	registration, err := parseRegistration(r)
	if err != nil {
		logStep(r.Context(), "oauth", "dcr", "validate", "rejected", err, nil)
		writeTokenRejection(w, err)
		return
	}
	client := &Client{ID: randomString(18), Name: registration.ClientName,
		RedirectURIs: registration.RedirectURIs, CreatedAt: time.Now()}
	if err := a.store.SaveClient(r.Context(), client); err != nil {
		logStep(r.Context(), "oauth", "dcr", "persist", "error", errRegisterServer, nil)
		writeTokenRejection(w, errRegisterServer)
		return
	}
	logEvent(r.Context(), "oauth", "dcr", "register", "success", map[string]any{
		"client_id_hash": fingerprint(client.ID),
		"redirect_count": len(client.RedirectURIs),
	})
	writeOAuthJSON(w, http.StatusCreated, client)
}

type registration struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

func parseRegistration(r *http.Request) (registration, error) {
	var request registration
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&request) != nil ||
		len(request.RedirectURIs) == 0 {
		return registration{}, errRegisterInvalid
	}
	return request, nil
}

func (a *AuthorizationServer) Authorize(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := r.URL.Query()
	clientID, redirectURI := query.Get("client_id"), query.Get("redirect_uri")

	if err := a.validateClient(ctx, clientID, redirectURI); err != nil {
		reject(ctx, w, "authorize", "validate_client", err, map[string]any{
			"client_id_hash":    fingerprint(clientID),
			"redirect_uri_hash": fingerprint(redirectURI),
		})
		return
	}
	if err := requirePKCE(query); err != nil {
		reject(ctx, w, "authorize", "validate_pkce", err, map[string]any{
			"client_id_hash": fingerprint(clientID),
		})
		return
	}
	session, err := a.startSession(ctx, query)
	if err != nil {
		reject(ctx, w, "authorize", "persist_session", err, map[string]any{
			"client_id_hash":    fingerprint(clientID),
			"redirect_uri_hash": fingerprint(redirectURI),
		})
		return
	}
	logEvent(withAuthFlowID(ctx, session.FlowID), "oauth", "authorize", "signin_redirect", "success", map[string]any{
		"client_id_hash":    fingerprint(clientID),
		"redirect_uri_hash": fingerprint(redirectURI),
		"pkce_method":       "S256",
	})
	secureRedirectHeaders(w)
	http.Redirect(w, r, a.signinURL(session), http.StatusFound)
}

// validateClient confirms the client is registered and the redirect URI is one
// of its registered callbacks. An unknown client must never be redirected.
func (a *AuthorizationServer) validateClient(ctx context.Context, clientID, redirectURI string) error {
	client, ok, err := a.store.GetClient(ctx, clientID)
	if err != nil || !ok || !contains(client.RedirectURIs, redirectURI) {
		return errInvalidClient
	}
	return nil
}

// requirePKCE enforces the authorization-code flow with S256 challenges only.
func requirePKCE(query url.Values) error {
	if query.Get("response_type") != "code" {
		return errPKCERequired
	}
	if query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" {
		return errPKCERequired
	}
	return nil
}

// startSession creates and persists the pending authorization session, holding
// the Signin-side state and PKCE verifier used when the callback arrives.
func (a *AuthorizationServer) startSession(ctx context.Context, query url.Values) (*Session, error) {
	now := time.Now()
	session := &Session{
		ID: randomString(18), FlowID: randomString(18),
		ClientID: query.Get("client_id"), State: query.Get("state"),
		RedirectURI: query.Get("redirect_uri"), Scope: query.Get("scope"),
		CodeChallenge: query.Get("code_challenge"),
		SigninState:   randomString(18), SigninVerifier: randomString(32),
		CreatedAt: now, ExpiresAt: now.Add(a.sessionTTL),
	}
	if err := a.store.SaveSession(ctx, session); err != nil {
		return nil, errRegisterServer
	}
	return session, nil
}

func (a *AuthorizationServer) signinURL(session *Session) string {
	return a.signin.AuthorizeURL(a.signinCallbackURL(), session.SigninState, pkceChallenge(session.SigninVerifier))
}

func (a *AuthorizationServer) SigninCallback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Get("error") != "" {
		reject(r.Context(), w, "signin_callback", "signin_result", errSigninAuthorization, nil)
		return
	}
	session, err := a.lookupSigninSession(r.Context(), query.Get("state"))
	if err != nil {
		reject(r.Context(), w, "signin_callback", "lookup_state", err, nil)
		return
	}
	ctx := withAuthFlowID(r.Context(), session.FlowID)
	if err := a.completeSignin(ctx, session, query.Get("code")); err != nil {
		fail(ctx, w, "signin_callback", "authorization_code_exchange", err, map[string]any{
			"error_kind":   errorKind(err),
			"error_detail": errorDetail(err),
		})
		return
	}
	location, err := a.redirectBack(session)
	if err != nil {
		reject(ctx, w, "signin_callback", "build_redirect", err, nil)
		return
	}
	secureRedirectHeaders(w)
	http.Redirect(w, r, location, http.StatusFound)
}

// lookupSigninSession resolves the pending session from the Signin-side state.
func (a *AuthorizationServer) lookupSigninSession(ctx context.Context, state string) (*Session, error) {
	session, ok, err := a.store.GetSessionByState(ctx, state)
	if err != nil || !ok {
		return nil, errUnknownSigninState
	}
	return session, nil
}

// completeSignin exchanges the Signin authorization code, then persists the
// session with the resulting Signin tokens so the token endpoint can use them.
func (a *AuthorizationServer) completeSignin(ctx context.Context, session *Session, code string) error {
	tokens, err := a.signin.ExchangeCode(ctx, code, session.SigninVerifier, a.signinCallbackURL())
	if err != nil {
		// Wrap the transport error so the log keeps its category while
		// errorKind/errorDetail can still inspect the underlying cause.
		return fmt.Errorf("%w: %w", errSigninTokenExchange, err)
	}
	session.SigninToken = tokens
	logEvent(ctx, "oauth", "signin_callback", "authorization_code_exchange", "success", map[string]any{
		"subject_hash": fingerprint(tokens.Subject),
	})
	if err := a.store.SaveSession(ctx, session); err != nil {
		return errAuthorizeStore
	}
	return nil
}

// redirectBack builds the client redirect carrying the authorization code and
// the state the client originally supplied.
func (a *AuthorizationServer) redirectBack(session *Session) (string, error) {
	redirect, err := url.Parse(session.RedirectURI)
	if err != nil {
		return "", errInvalidRedirectURI
	}
	values := redirect.Query()
	values.Set("code", session.ID)
	values.Set("state", session.State)
	redirect.RawQuery = values.Encode()
	return redirect.String(), nil
}

func (a *AuthorizationServer) Token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		a.exchangeAuthorizationCode(w, r)
	case "refresh_token":
		a.exchangeRefreshToken(w, r)
	default:
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
	}
}

func (a *AuthorizationServer) exchangeAuthorizationCode(w http.ResponseWriter, r *http.Request) {
	session, err := a.consumeCodeSession(r)
	if err != nil {
		writeTokenRejection(w, err)
		return
	}
	token, refresh := a.newToken(session.ClientID, session.SigninToken.Subject, session.SigninToken)
	if err := a.store.SaveToken(r.Context(), token, refresh, token.ExpiresAt); err != nil {
		writeTokenRejection(w, errTokenServer)
		return
	}
	writeTokenResponse(w, token, refresh, a.tokenTTL, session.Scope)
}

// consumeCodeSession atomically consumes the authorization code and confirms
// the code was issued to this client, for this redirect URI, with this PKCE verifier.
func (a *AuthorizationServer) consumeCodeSession(r *http.Request) (*Session, error) {
	session, ok, err := a.store.ConsumeSession(r.Context(), r.Form.Get("code"))
	if err != nil || !ok {
		return nil, errInvalidGrant
	}
	if r.Form.Get("client_id") != session.ClientID || r.Form.Get("redirect_uri") != session.RedirectURI {
		return nil, errInvalidGrant
	}
	if pkceChallenge(r.Form.Get("code_verifier")) != session.CodeChallenge {
		return nil, errInvalidGrant
	}
	return session, nil
}

func (a *AuthorizationServer) exchangeRefreshToken(w http.ResponseWriter, r *http.Request) {
	old, ok, err := a.store.ConsumeRefresh(r.Context(), r.Form.Get("refresh_token"), r.Form.Get("client_id"))
	if err != nil || !ok {
		writeTokenRejection(w, errInvalidGrant)
		return
	}
	token, refresh := a.newToken(old.ClientID, old.Subject, old.signinTokens())
	if err := a.store.SaveToken(r.Context(), token, refresh, token.ExpiresAt); err != nil {
		writeTokenRejection(w, errTokenServer)
		return
	}
	writeTokenResponse(w, token, refresh, a.tokenTTL, "")
}

// newToken mints an access token and its single-use refresh token, carrying the
// upstream Signin session forward so later tool calls can renew it.
func (a *AuthorizationServer) newToken(clientID, subject string, signin SigninTokens) (*Token, string) {
	refresh := randomString(32)
	token := &Token{
		AccessToken: randomString(32), ClientID: clientID, Subject: subject,
		SigninToken: signin.AccessToken, SigninRefreshToken: signin.RefreshToken,
		SigninExpiresAt: signin.ExpiresAt, RefreshToken: refresh,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(a.tokenTTL),
	}
	return token, refresh
}

func writeTokenResponse(w http.ResponseWriter, token *Token, refresh string, ttl time.Duration, scope string) {
	response := map[string]any{
		"access_token": token.AccessToken, "token_type": "Bearer",
		"expires_in": int64(ttl.Seconds()), "refresh_token": refresh,
	}
	if scope != "" {
		response["scope"] = scope
	}
	writeOAuthJSON(w, http.StatusOK, response)
}

func writeTokenRejection(w http.ResponseWriter, err error) {
	rejection := oauthErrorOf(err)
	writeOAuthJSON(w, rejection.status, map[string]string{"error": rejection.code})
}

func (a *AuthorizationServer) JWKS(w http.ResponseWriter, r *http.Request) {
	if provider, ok := a.signin.(ActorJWKSProvider); ok {
		writeOAuthJSON(w, http.StatusOK, provider.ActorJWKS())
		return
	}
	writeOAuthJSON(w, http.StatusOK, map[string]any{"keys": []any{}})
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
