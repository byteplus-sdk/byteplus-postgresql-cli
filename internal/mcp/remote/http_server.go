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
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/tools"
)

// serverName is the MCP serverInfo name the hosted server reports.
const serverName = "byteplus-postgresql-remote-mcp"

// NewHandler builds the hosted HTTP handler: OAuth metadata, DCR, the
// authorization-code flow, the protected /mcp transport, and health probes.
func NewHandler(opts HTTPOptions, logger *slog.Logger) (http.Handler, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if strings.TrimSpace(opts.PublicURL) == "" || strings.TrimSpace(opts.Issuer) == "" {
		return nil, errors.New("remote MCP requires public URL and issuer")
	}
	if opts.Signin == nil {
		return nil, errors.New("remote MCP requires a Signin provider")
	}
	if opts.OAuthStore == nil {
		opts.OAuthStore = NewMemoryStore()
	}
	if opts.Tools == nil {
		opts.Tools = BytePlusToolProvider{Options: tools.Options{}}
	}
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = 5 * time.Minute
	}

	// Sessions live in this process's memory, so the deployment must route every
	// request carrying an Mcp-Session-Id back to the pod that created it (APIG
	// session affinity). Without that, a follow-up call lands on another replica
	// and 404s as "session expired".
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		server := mcp.NewServer(&mcp.Implementation{
			Name: serverName, Version: serverVersion(opts),
		}, &mcp.ServerOptions{Logger: logger})
		if err := opts.Tools.Register(server); err != nil {
			logger.Error("register MCP tools", "error", err)
		}
		return server
	}, &mcp.StreamableHTTPOptions{
		Stateless: false, JSONResponse: true, SessionTimeout: opts.SessionTTL,
	})

	mux := http.NewServeMux()
	as := NewAuthorizationServer(opts)
	rs := NewResourceServer(opts)
	mux.HandleFunc("/.well-known/oauth-protected-resource", rs.Metadata)
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", rs.Metadata)
	mux.HandleFunc("/.well-known/oauth-authorization-server", as.Metadata)
	mux.HandleFunc("/register", as.Register)
	mux.HandleFunc("/authorize", as.Authorize)
	mux.HandleFunc("/token", as.Token)
	mux.HandleFunc("/signin/oauth/callback", as.SigninCallback)
	mux.HandleFunc("/oauth/jwks", as.JWKS)
	mux.HandleFunc("/healthz", healthHandler)
	mux.HandleFunc("/readyz", readinessHandler(opts))
	mux.HandleFunc("/metrics", metricsHandler)
	mux.Handle("/mcp", rs.Middleware(mcpHandler))
	return observeRequest(accessLogContext(mux, logger)), nil
}

// ServeHTTP builds the handler and serves it until the context is cancelled.
func ServeHTTP(ctx context.Context, opts HTTPOptions) error {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	handler, err := NewHandler(opts, logger)
	if err != nil {
		return err
	}
	port := opts.Port
	if port == 0 {
		port = 8080
	}
	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func serverVersion(opts HTTPOptions) string {
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		return "dev"
	}
	return version
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// readinessHandler probes the OAuth store and the Signin endpoint with short
// deadlines so the platform gets a fast 503 instead of a gateway timeout.
func readinessHandler(opts HTTPOptions) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		probeCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if opts.OAuthStore != nil {
			if err := opts.OAuthStore.Ping(probeCtx); err != nil {
				http.Error(w, "oauth store unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		if opts.Signin != nil {
			if err := opts.Signin.Ready(probeCtx); err != nil {
				http.Error(w, "signin unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
	}
}
