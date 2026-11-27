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

// Command remote-mcp runs the hosted Remote MCP server. It is a separate
// binary from the CLI so the OAuth/Redis/HTTP dependencies never reach the
// stdio-focused user-facing command tree.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/remote"
	remoteconfig "github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/remote/config"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/tools"
)

// Version is stamped at build time via ldflags.
var Version = "dev"

func main() {
	cfg, err := remoteconfig.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	options, err := buildOptions(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	options.Logger = logger
	byteplus.SetRequestSource(byteplus.RequestSourceRemoteMCP)
	byteplus.SetRequestSourceVersion(Version)
	logStartup(logger, cfg)
	if err := remote.ServeHTTP(context.Background(), options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// storeStrategy builds one OAuth store backend.
type storeStrategy func(remoteconfig.Config) (remote.Store, error)

var storeStrategies = map[string]storeStrategy{
	"memory": func(remoteconfig.Config) (remote.Store, error) {
		return remote.NewMemoryStore(), nil
	},
	"redis": func(cfg remoteconfig.Config) (remote.Store, error) {
		store, err := remote.NewRedisStore(cfg.Redis.URL, cfg.Redis.Prefix)
		if err != nil {
			return nil, err
		}
		// Fail at startup instead of on the first OAuth request: an explicitly
		// configured redis backend that is unreachable must not degrade to memory.
		ctx, cancel := context.WithTimeout(context.Background(), redisStartupProbeTimeout)
		defer cancel()
		if err := store.Ping(ctx); err != nil {
			return nil, fmt.Errorf("MCP_OAUTH_STORE=redis but Redis is unreachable: %w", err)
		}
		return store, nil
	},
}

const redisStartupProbeTimeout = 5 * time.Second

func buildStore(cfg remoteconfig.Config) (remote.Store, error) {
	strategy, ok := storeStrategies[cfg.Redis.Store]
	if !ok {
		return nil, fmt.Errorf("unsupported MCP_OAUTH_STORE %q", cfg.Redis.Store)
	}
	return strategy(cfg)
}

func buildOptions(cfg remoteconfig.Config) (remote.HTTPOptions, error) {
	store, err := buildStore(cfg)
	if err != nil {
		return remote.HTTPOptions{}, err
	}

	signin, err := remote.NewHTTPSignin(
		cfg.OAuth.SigninBaseURL,
		cfg.OAuth.ClientID,
		cfg.OAuth.ClientSecret,
		cfg.OAuth.Scope,
		cfg.Actor.Issuer,
		cfg.Actor.Subject,
		cfg.Actor.KeyPEM,
	)
	if err != nil {
		return remote.HTTPOptions{}, err
	}

	return remote.HTTPOptions{
		Port:       cfg.Runtime.Port,
		PublicURL:  cfg.Public.MCPURL,
		Issuer:     cfg.Public.Issuer,
		SessionTTL: cfg.Runtime.SessionTimeout,
		OAuthStore: store,
		Signin:     signin,
		Version:    Version,
		Resources:  remote.BytePlusResourceResolver{WorkspaceRef: cfg.Scope.WorkspaceRef},
		Tools: remote.BytePlusToolProvider{Options: tools.Options{
			WorkspaceRef: cfg.Scope.WorkspaceRef,
			ServiceCode:  cfg.Gateway.ServiceCode,
			Provider:     byteplus.ProviderBytePlus,
			Version:      Version,
		}},
	}, nil
}

func logStartup(logger *slog.Logger, cfg remoteconfig.Config) {
	logger.Info("mcp_event",
		"event", "mcp_event",
		"component", "server",
		"operation", "startup",
		"stage", "config",
		"status", "success",
		"details", map[string]any{
			"store_mode": cfg.Redis.Store,
			"port":       cfg.Runtime.Port,
			"version":    Version,
		},
	)
}
