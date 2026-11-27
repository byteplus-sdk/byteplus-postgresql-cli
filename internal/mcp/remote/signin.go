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
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// This file talks to the upstream BytePlus Signin service and signs the Actor
// JWT that identifies this MCP server during STS token exchange.

// SigninAuthorizePath and SigninTokenPath are the BytePlus Signin OAuth paths.
// They match the constants the CLI's browser login uses.
const (
	SigninAuthorizePath = "/authorize/oauth/authorize"
	SigninTokenPath     = "/authorize/oauth/token"
)

type HTTPSignin struct {
	BaseURL       string
	AuthorizePath string
	TokenPath     string
	ClientID      string
	ClientSecret  string
	Scope         string
	HTTPClient    *http.Client
	ActorIssuer   string
	ActorSubject  string
	ActorSigner   *actorSigner
}

const (
	signinProbeTimeout = 3 * time.Second
	// Kept well under the platform invocation timeout so a slow Signin endpoint
	// surfaces as a 502 instead of being killed as "invoke function timed out".
	signinRequestTimeout = 10 * time.Second
)

func NewHTTPSignin(baseURL, clientID, clientSecret, scope string, actorIssuer, actorSubject string, actorKeyPEM []byte) (*HTTPSignin, error) {
	if strings.TrimSpace(baseURL) == "" {
		return nil, fmt.Errorf("signin base URL is required")
	}
	signer, err := newActorSigner(actorIssuer, actorSubject, actorKeyPEM)
	if len(actorKeyPEM) > 0 && err != nil {
		return nil, err
	}
	return &HTTPSignin{
		BaseURL: strings.TrimRight(baseURL, "/"), AuthorizePath: SigninAuthorizePath,
		TokenPath: SigninTokenPath, ClientID: clientID, ClientSecret: clientSecret,
		Scope: scope, HTTPClient: &http.Client{Timeout: signinRequestTimeout},
		ActorIssuer: actorIssuer, ActorSubject: actorSubject,
		ActorSigner: signer,
	}, nil
}

func (s *HTTPSignin) endpoint(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return s.BaseURL + "/" + strings.TrimLeft(path, "/")
}

func (s *HTTPSignin) AuthorizeURL(redirectURI, state, challenge string) string {
	query := url.Values{
		"response_type": {"code"}, "client_id": {s.ClientID}, "redirect_uri": {redirectURI},
		"scope": {s.Scope}, "state": {state}, "code_challenge": {challenge},
		"code_challenge_method": {"S256"},
	}
	return s.endpoint(s.AuthorizePath) + "?" + query.Encode()
}

func (s *HTTPSignin) ExchangeCode(ctx context.Context, code, verifier, redirectURI string) (SigninTokens, error) {
	return s.post(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier},
		"redirect_uri": {redirectURI}, "client_id": {s.ClientID}, "client_secret": {s.ClientSecret},
	})
}

func (s *HTTPSignin) Refresh(ctx context.Context, refreshToken string) (SigninTokens, error) {
	return s.post(ctx, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refreshToken},
		"client_id": {s.ClientID}, "client_secret": {s.ClientSecret},
	})
}

func (s *HTTPSignin) ExchangeSTS(ctx context.Context, subjectToken, actorToken string) (*STSCredentials, error) {
	values := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"client_id":  {s.ClientID}, "client_secret": {s.ClientSecret},
		"subject_token":        {subjectToken},
		"subject_token_type":   {"urn:ietf:params:oauth:token-type:access_token"},
		"requested_token_type": {"urn:ietf:params:oauth:token-type:access_token_sts"},
	}
	if actorToken != "" {
		values.Set("actor_token", actorToken)
		values.Set("actor_token_type", "urn:ietf:params:oauth:token-type:access_token")
	}
	tokens, err := s.post(ctx, values)
	if err != nil {
		return nil, err
	}
	var credentials STSCredentials
	if err := json.Unmarshal([]byte(tokens.AccessToken), &credentials); err != nil {
		return nil, fmt.Errorf("decode STS credentials: %w", err)
	}
	return &credentials, nil
}

func (s *HTTPSignin) Ready(ctx context.Context) error {
	if s.ClientID == "" || s.ClientSecret == "" {
		return fmt.Errorf("signin client credentials are required")
	}
	probeCtx, cancel := context.WithTimeout(ctx, signinProbeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(probeCtx, http.MethodHead, s.BaseURL, nil)
	if err != nil {
		return err
	}
	response, err := s.HTTPClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusInternalServerError {
		return fmt.Errorf("signin returned status %d", response.StatusCode)
	}
	return nil
}

type signinResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	TokenType        string `json:"token_type"`
	ExpiresIn        int64  `json:"expires_in"`
	Subject          string `json:"sub"`
	IDToken          string `json:"id_token"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (s *HTTPSignin) post(ctx context.Context, values url.Values) (SigninTokens, error) {
	requestCtx, cancel := context.WithTimeout(ctx, signinRequestTimeout)
	defer cancel()
	started := time.Now()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, s.endpoint(s.TokenPath), strings.NewReader(values.Encode()))
	if err != nil {
		return SigninTokens{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := s.HTTPClient.Do(request)
	if err != nil {
		return SigninTokens{}, fmt.Errorf("signin token request: %w", err)
	}
	defer response.Body.Close()
	// The upstream request id is the only handle Signin support has for a token
	// call, so it is recorded on success as well as on failure.
	call := signinCall{
		grantType:         values.Get("grant_type"),
		statusCode:        response.StatusCode,
		upstreamRequestID: signinRequestID(response.Header),
		duration:          time.Since(started),
	}
	var payload signinResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		call.errorCode = "decode_response"
		call.log(ctx, "error")
		return SigninTokens{}, fmt.Errorf("decode signin token response (status %d, upstream_request_id %q): %w",
			response.StatusCode, call.upstreamRequestID, err)
	}
	if response.StatusCode >= http.StatusBadRequest || payload.Error != "" {
		call.errorCode = payload.Error
		call.log(ctx, "error")
		return SigninTokens{}, fmt.Errorf("signin token request failed (status %d, upstream_request_id %q): %s %s",
			response.StatusCode, call.upstreamRequestID, payload.Error, payload.ErrorDescription)
	}
	call.expiresIn = payload.ExpiresIn
	call.log(ctx, "success")
	expiresAt := time.Time{}
	if payload.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	}
	return SigninTokens{AccessToken: payload.AccessToken, RefreshToken: payload.RefreshToken,
		Subject: payload.Subject, ExpiresAt: expiresAt}, nil
}

// signinRequestID extracts the upstream correlation id so a token call can be
// traced in Signin's own logs.
func signinRequestID(headers http.Header) string {
	for _, name := range []string{
		"X-Tt-Logid",
		"X-Request-Id",
		"X-Request-ID",
		"X-Log-Id",
		"X-Logid",
	} {
		if value := strings.TrimSpace(headers.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

// signinCall captures one upstream token request so success and failure share
// the same log shape and the same correlation id.
type signinCall struct {
	grantType         string
	statusCode        int
	upstreamRequestID string
	errorCode         string
	expiresIn         int64
	duration          time.Duration
}

// log records the call with the upstream correlation id as its own field, so it
// stays queryable even when the error text is truncated or re-wrapped upstream.
func (c signinCall) log(ctx context.Context, status string) {
	details := map[string]any{
		"status_code": c.statusCode,
		"grant_type":  c.grantType,
		"duration_ms": c.duration.Milliseconds(),
	}
	if c.upstreamRequestID != "" {
		details["upstream_request_id"] = c.upstreamRequestID
	}
	if c.errorCode != "" {
		details["error_code"] = c.errorCode
	}
	if c.expiresIn > 0 {
		details["expires_in_seconds"] = c.expiresIn
	}
	logEvent(ctx, "sts", "signin_token", "request", status, details)
}

func (s *HTTPSignin) ActorToken(audience string) (string, error) {
	if s.ActorSigner == nil {
		return "", nil
	}
	return s.ActorSigner.sign(audience)
}

// ActorAudience is the token endpoint that validates the actor JWT, so it is
// also the JWT's audience.
func (s *HTTPSignin) ActorAudience() string {
	return s.endpoint(s.TokenPath)
}

func (s *HTTPSignin) ActorJWKS() map[string]any {
	if s.ActorSigner == nil {
		return map[string]any{"keys": []any{}}
	}
	return s.ActorSigner.jwks()
}

const actorKeyID = "mcp-actor-key-1"

type actorSigner struct {
	key     *rsa.PrivateKey
	issuer  string
	subject string
}

func newActorSigner(issuer, subject string, keyPEM []byte) (*actorSigner, error) {
	if len(strings.TrimSpace(string(keyPEM))) == 0 {
		return nil, fmt.Errorf("actor RSA private key is required")
	}
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return nil, fmt.Errorf("invalid PEM private key")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		parsed, parseErr := x509.ParsePKCS8PrivateKey(block.Bytes)
		if parseErr != nil {
			return nil, fmt.Errorf("parse private key: %v / %v", err, parseErr)
		}
		var ok bool
		key, ok = parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("private key is not RSA")
		}
	}
	return &actorSigner{key: key, issuer: issuer, subject: subject}, nil
}

func (s *actorSigner) sign(audience string) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": s.issuer,
		"sub": s.subject,
		"aud": audience,
		"iat": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(),
		"jti": base64.RawURLEncoding.EncodeToString(nonce),
	})
	token.Header["kid"] = actorKeyID
	return token.SignedString(s.key)
}

func (s *actorSigner) jwks() map[string]any {
	publicKey := &s.key.PublicKey
	return map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA",
			"kid": actorKeyID,
			"use": "sig",
			"alg": "RS256",
			"n":   base64.RawURLEncoding.EncodeToString(publicKey.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(publicKey.E)).Bytes()),
		}},
	}
}
