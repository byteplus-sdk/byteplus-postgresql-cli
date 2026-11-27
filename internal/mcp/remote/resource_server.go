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
	"strings"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/common"
)

// This file implements the Resource Server role: it guards /mcp with bearer
// tokens, exchanges them for STS credentials, and publishes RFC 9728 metadata.

// ResourceServer is the RS half of this process. It guards /mcp with bearer
// tokens issued by the AS in this same binary, exchanges them for STS
// credentials, and publishes the protected-resource metadata that MCP clients
// use to discover the authorization server.
type ResourceServer struct {
	publicURL string
	issuer    string
	tokens    Store
	sts       stsResolver
	resources ResourceResolver
}

func NewResourceServer(opts HTTPOptions) ResourceServer {
	return ResourceServer{
		publicURL: opts.PublicURL,
		issuer:    strings.TrimRight(opts.Issuer, "/"),
		tokens:    opts.OAuthStore,
		sts:       newSTSResolver(opts),
		resources: opts.Resources,
	}
}

// Middleware authenticates the request, resolves STS credentials, and injects
// both into the context before handing off to the MCP transport.
func (s ResourceServer) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, token, ok := s.authenticate(w, r)
		if !ok {
			return
		}
		credentials, ok := s.resolveCredentials(w, r, raw, token)
		if !ok {
			return
		}
		if err := s.authorizeScope(r); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(s.withCredentials(r.Context(), credentials)))
	})
}

// authenticate extracts and validates the bearer token. It writes the 401
// challenge itself and reports whether the request may continue.
func (s ResourceServer) authenticate(w http.ResponseWriter, r *http.Request) (string, *Token, bool) {
	raw, ok := bearerToken(r)
	if !ok {
		s.challenge(w, "Bearer access token is required")
		return "", nil, false
	}
	token, ok, err := s.tokens.GetToken(r.Context(), raw)
	if err != nil || !ok {
		remoteMetrics.authFailures.Add(1)
		logEvent(r.Context(), "oauth", "resource_auth", "access_token", "rejected", map[string]any{
			"token_hash":     fingerprint(raw),
			"error_category": "invalid_or_expired_token",
		})
		s.challenge(w, "invalid or expired access token")
		return "", nil, false
	}
	logEvent(r.Context(), "oauth", "resource_auth", "access_token", "success", map[string]any{
		"token_hash": fingerprint(raw),
	})
	return raw, token, true
}

// resolveCredentials exchanges the access token for STS credentials, mapping
// dependency outages to 503 and exchange failures to 502.
func (s ResourceServer) resolveCredentials(w http.ResponseWriter, r *http.Request, raw string, token *Token) (*STSCredentials, bool) {
	credentials, err := s.sts.resolve(r.Context(), raw, token)
	if err != nil {
		writeSTSFailure(r.Context(), w, raw, err)
		return nil, false
	}
	return credentials, true
}

// authorizeScope rejects requests that target resources outside the configured
// workspace scope.
func (s ResourceServer) authorizeScope(r *http.Request) error {
	if s.resources == nil {
		return nil
	}
	return s.resources.Validate(r.Context(), map[string]any{
		"workspace_id": r.URL.Query().Get("workspace_id"),
		"branch_id":    r.URL.Query().Get("branch_id"),
	})
}

// withCredentials makes the STS credentials available to the MCP tools.
func (s ResourceServer) withCredentials(ctx context.Context, credentials *STSCredentials) context.Context {
	ctx = common.WithRequestCredentials(ctx, common.RequestCredentials{
		AccessKeyID:     credentials.AccessKeyID,
		SecretAccessKey: credentials.SecretAccessKey,
		SessionToken:    credentials.SessionToken,
	})
	return withSTSCredentials(ctx, credentials)
}

// challenge answers 401 with the RFC 9728 resource-metadata pointer so clients
// can discover the authorization server without prior configuration.
func (s ResourceServer) challenge(w http.ResponseWriter, description string) {
	w.Header().Set("WWW-Authenticate",
		`Bearer resource_metadata="`+s.issuer+`/.well-known/oauth-protected-resource/mcp", error="invalid_token"`)
	http.Error(w, description, http.StatusUnauthorized)
}

// Metadata serves RFC 9728 protected-resource metadata for this MCP endpoint.
func (s ResourceServer) Metadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"resource":                 s.publicURL,
		"authorization_servers":    []string{s.issuer},
		"scopes_supported":         []string{"mcp:tools", "offline_access"},
		"bearer_methods_supported": []string{"header"},
	})
}

// bearerToken extracts the access token, rejecting malformed or whitespace-bearing
// headers so they never reach the store lookup.
func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(header, "Bearer ") {
		return "", false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if raw == "" || strings.ContainsAny(raw, " \t\r\n") {
		return "", false
	}
	return raw, true
}

// writeSTSFailure maps a resolution error to a response: dependency outages
// become 503 so clients can retry, everything else stays a 502.
func writeSTSFailure(ctx context.Context, w http.ResponseWriter, raw string, err error) {
	logEvent(ctx, "sts", "resolve_credentials", "exchange", "error", map[string]any{
		"token_hash":     fingerprint(raw),
		"error_category": "sts_exchange",
	})
	status := http.StatusBadGateway
	if isDependencyUnavailable(err) {
		status = http.StatusServiceUnavailable
	}
	http.Error(w, "STS exchange failed", status)
}
