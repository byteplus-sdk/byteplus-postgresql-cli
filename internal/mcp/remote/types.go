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

// Package remote implements the hosted Remote MCP server: the OAuth
// authorization server, the protected-resource middleware, the STS credential
// exchange, and the shared OAuth state store. It must not import CLI command
// execution or local login state; the only credential source is the
// OAuth -> Signin -> STS chain.
package remote

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/tools"
)

// STSCredentials are the temporary AK/SK + session token Signin mints for one
// MCP access token.
type STSCredentials struct {
	AccessKeyID     string    `json:"access_key_id"`
	SecretAccessKey string    `json:"secret_access_key"`
	SessionToken    string    `json:"session_token"`
	ExpiredTime     time.Time `json:"expired_time"`
}

// ToolProvider registers the MCP tool catalog on a server instance.
type ToolProvider interface {
	Register(*mcp.Server) error
}

// ResourceResolver validates that a request targets resources inside the
// configured scope.
type ResourceResolver interface {
	Validate(context.Context, map[string]any) error
}

// SigninProvider talks to the upstream BytePlus Signin service.
type SigninProvider interface {
	AuthorizeURL(redirectURI, state, challenge string) string
	ExchangeCode(context.Context, string, string, string) (SigninTokens, error)
	Refresh(context.Context, string) (SigninTokens, error)
	ExchangeSTS(context.Context, string, string) (*STSCredentials, error)
	Ready(context.Context) error
}

// ActorTokenProvider signs the actor JWT that identifies this MCP server during
// STS token exchange.
type ActorTokenProvider interface {
	ActorToken(string) (string, error)
}

// ActorAudienceProvider names the audience an actor JWT must target: the Signin
// token endpoint that will verify it.
type ActorAudienceProvider interface {
	ActorAudience() string
}

// ActorJWKSProvider publishes the public half of the actor key.
type ActorJWKSProvider interface {
	ActorJWKS() map[string]any
}

// SigninTokens is the upstream Signin session carried by one MCP token.
type SigninTokens struct {
	AccessToken  string
	RefreshToken string
	Subject      string
	ExpiresAt    time.Time
}

// HTTPOptions configures the hosted server.
type HTTPOptions struct {
	Port           int
	PublicURL      string
	Issuer         string
	TokenTTL       time.Duration
	SessionTTL     time.Duration
	OAuthStore     Store
	Signin         SigninProvider
	Resources      ResourceResolver
	Tools          ToolProvider
	HandlerTimeout time.Duration
	// Version is reported in the MCP serverInfo.
	Version string
	Logger  *slog.Logger
}

// Store persists OAuth state. Two implementations exist: memoryStore for
// single-instance runs and redisStore for deployments that need shared state
// across replicas.
type Store interface {
	SaveClient(context.Context, *Client) error
	GetClient(context.Context, string) (*Client, bool, error)
	SaveSession(context.Context, *Session) error
	GetSessionByState(context.Context, string) (*Session, bool, error)
	ConsumeSession(context.Context, string) (*Session, bool, error)
	DeleteSession(context.Context, string) error
	SaveToken(context.Context, *Token, string, time.Time) error
	GetToken(context.Context, string) (*Token, bool, error)
	// UpdateSigninSession persists a renewed upstream Signin session on an
	// existing token and, when the MCP refresh mapping is still live, on that
	// mapping too. It must never resurrect a consumed refresh token, and it
	// keeps each entry's existing expiry.
	UpdateSigninSession(context.Context, *Token) error
	ConsumeRefresh(context.Context, string, string) (*Token, bool, error)
	GetSTSCredentials(context.Context, string) (*STSCredentials, bool, error)
	SaveSTSCredentials(context.Context, string, *STSCredentials, time.Duration) error
	TryLock(context.Context, string, time.Duration) (bool, func() error, error)
	Ping(context.Context) error
}

// Client is one dynamically registered OAuth client.
type Client struct {
	ID           string    `json:"client_id"`
	Name         string    `json:"client_name,omitempty"`
	RedirectURIs []string  `json:"redirect_uris"`
	CreatedAt    time.Time `json:"created_at"`
}

// Session is one in-flight authorization-code flow.
type Session struct {
	ID             string
	FlowID         string
	ClientID       string
	State          string
	RedirectURI    string
	Scope          string
	CodeChallenge  string
	SigninState    string
	SigninVerifier string
	SigninToken    SigninTokens
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

// Token is one issued MCP access token.
type Token struct {
	AccessToken  string
	ClientID     string
	Subject      string
	SigninToken  string
	RefreshToken string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	// SigninRefreshToken and SigninExpiresAt track the upstream Signin session
	// so an expired Signin access token can be renewed instead of forcing the
	// user through authorization again.
	SigninRefreshToken string
	SigninExpiresAt    time.Time
}

// signinTokens rebuilds the Signin session carried by this MCP token.
func (t *Token) signinTokens() SigninTokens {
	return SigninTokens{
		AccessToken:  t.SigninToken,
		RefreshToken: t.SigninRefreshToken,
		ExpiresAt:    t.SigninExpiresAt,
	}
}

// BytePlusResourceResolver enforces the optional WORKSPACE_REF hard scope.
type BytePlusResourceResolver struct {
	WorkspaceRef string
}

func (r BytePlusResourceResolver) Validate(_ context.Context, values map[string]any) error {
	if r.WorkspaceRef == "" {
		return nil
	}
	value, ok := values["workspace_id"].(string)
	if ok && strings.TrimSpace(value) != "" && strings.TrimSpace(value) != r.WorkspaceRef {
		return fmt.Errorf("workspace_id is outside the configured Remote MCP scope")
	}
	return nil
}

// BytePlusToolProvider registers the shared tool catalog for hosted requests.
type BytePlusToolProvider struct {
	Options tools.Options
}

func (p BytePlusToolProvider) Register(server *mcp.Server) error {
	opts := p.Options
	opts.OnToolError = logToolFailure
	return tools.RegisterTools(server, opts)
}

// logToolFailure records a failed tool call. Tool calls run after the
// OAuth/STS hop, so their failures never reach the signin_token logs; without
// this the AIDAP request id would be lost and the failure would have no
// correlation handle at all.
func logToolFailure(ctx context.Context, tool string, err error) {
	details := byteplus.BytePlusErrorDetailsFromErr(err)
	fields := map[string]any{
		"tool":           tool,
		"error_category": "tool_execution_failed",
	}
	if details.ErrorCode != "" {
		fields["error_code"] = details.ErrorCode
	}
	if details.StatusCode != "" {
		fields["status_code"] = details.StatusCode
	}
	if details.RequestID != "" {
		fields["upstream_request_id"] = details.RequestID
	}
	if details.Message != "" {
		fields["message"] = details.Message
	}
	logEvent(ctx, "tools", "call", "result", "error", fields)
}

// HandlerProvider is implemented by transports that expose an http.Handler.
type HandlerProvider interface {
	Handler() http.Handler
}
