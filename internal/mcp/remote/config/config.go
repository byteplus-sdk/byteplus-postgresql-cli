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

// Package config loads the hosted Remote MCP configuration from the environment.
package config

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// DefaultRedisPrefix namespaces OAuth keys for this product in a shared Redis.
const DefaultRedisPrefix = "byteplus:postgresql:mcp:oauth:"

type Config struct {
	Runtime RuntimeConfig
	Public  PublicConfig
	OAuth   OAuthConfig
	Redis   RedisConfig
	Actor   ActorConfig
	Scope   ScopeConfig
	Gateway GatewayConfig
}

type RuntimeConfig struct {
	Port           int
	SessionTimeout time.Duration
}

type PublicConfig struct {
	MCPURL string
	Issuer string
}

type OAuthConfig struct {
	SigninBaseURL string
	ClientID      string
	ClientSecret  string
	Scope         string
}

type RedisConfig struct {
	Store    string
	URL      string
	Prefix   string
	Username string
	Password string
}

type ActorConfig struct {
	Issuer  string
	Subject string
	KeyPEM  []byte
}

type ScopeConfig struct {
	WorkspaceRef string
}

// GatewayConfig holds what the AIDAP gateway needs to accept calls made with
// Signin-issued STS.
type GatewayConfig struct {
	// ServiceCode is the ServiceCode declared when the Signin OAuth client was
	// registered. Calls made with that STS must send it as callerService.
	ServiceCode string
}

// Lookup reads one environment variable.
type Lookup func(string) string

func Load() (Config, error) {
	return LoadFrom(lookupEnv)
}

func LoadFrom(lookup Lookup) (Config, error) {
	get := func(name string) string {
		if lookup == nil {
			return ""
		}
		return strings.TrimSpace(lookup(name))
	}
	port, err := parsePositiveInt(get("PORT"), 8080)
	if err != nil {
		return Config{}, fmt.Errorf("PORT: %w", err)
	}
	sessionTimeout, err := parseDuration(get("MCP_SESSION_TIMEOUT"), 5*time.Minute)
	if err != nil {
		return Config{}, fmt.Errorf("MCP_SESSION_TIMEOUT: %w", err)
	}
	scope := first(get, "MCP_SIGNIN_SCOPE")
	if scope == "" {
		scope = "openapi"
	}
	signinBaseURL := first(get, "MCP_SIGNIN_BASE_URL")
	if signinBaseURL == "" {
		signinBaseURL = byteplus.DefaultConsoleEndpoint
	}
	redisURL := first(get, "REDIS_URL", "MCP_OAUTH_REDIS_URL", "REDIS_ADDRESS")
	redisURL, err = normalizeRedisURL(redisURL, get("REDIS_USERNAME"), get("REDIS_USER"), get("REDIS_PASSWORD"))
	if err != nil {
		return Config{}, fmt.Errorf("Redis configuration: %w", err)
	}
	actorKey, err := decodeActorKey(get)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Runtime: RuntimeConfig{Port: port, SessionTimeout: sessionTimeout},
		Public:  PublicConfig{MCPURL: get("MCP_PUBLIC_URL"), Issuer: get("MCP_OUR_ISSUER")},
		OAuth: OAuthConfig{
			SigninBaseURL: signinBaseURL,
			ClientID:      get("MCP_SIGNIN_CLIENT_ID"), ClientSecret: get("MCP_SIGNIN_CLIENT_SECRET"),
			Scope: scope,
		},
		Redis: RedisConfig{
			Store: first(get, "MCP_OAUTH_STORE"), URL: redisURL,
			Prefix:   first(get, "MCP_OAUTH_REDIS_PREFIX"),
			Username: first(get, "REDIS_USERNAME", "REDIS_USER"), Password: get("REDIS_PASSWORD"),
		},
		Actor: ActorConfig{
			Issuer: get("MCP_ACTOR_ISSUER"), Subject: get("MCP_ACTOR_SUBJECT"), KeyPEM: actorKey,
		},
		Scope:   ScopeConfig{WorkspaceRef: first(get, "WORKSPACE_REF", "MCP_WORKSPACE_REF")},
		Gateway: GatewayConfig{ServiceCode: get("MCP_SERVICE_CODE")},
	}
	// OAuth is always on, so the store backend must be chosen explicitly:
	// there is no safe default between a shared Redis and per-process memory.
	if cfg.Redis.Store == "" {
		return Config{}, fmt.Errorf("MCP_OAUTH_STORE is required: set it to redis or memory")
	}
	if cfg.Redis.Prefix == "" {
		cfg.Redis.Prefix = DefaultRedisPrefix
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.Public.MCPURL == "" || c.Public.Issuer == "" {
		return fmt.Errorf("MCP_PUBLIC_URL and MCP_OUR_ISSUER are required")
	}
	for name, value := range map[string]string{"MCP_PUBLIC_URL": c.Public.MCPURL, "MCP_OUR_ISSUER": c.Public.Issuer} {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return fmt.Errorf("%s must be an absolute HTTPS URL", name)
		}
	}
	if !strings.HasSuffix(strings.TrimRight(c.Public.MCPURL, "/"), "/mcp") {
		return fmt.Errorf("MCP_PUBLIC_URL must end with /mcp")
	}
	switch c.Redis.Store {
	case "memory":
	case "redis":
		if c.Redis.URL == "" {
			return fmt.Errorf("REDIS_URL is required when MCP_OAUTH_STORE=redis")
		}
	default:
		return fmt.Errorf("MCP_OAUTH_STORE must be redis or memory, got %q", c.Redis.Store)
	}
	for name, value := range map[string]string{
		"MCP_SIGNIN_BASE_URL":      c.OAuth.SigninBaseURL,
		"MCP_SIGNIN_CLIENT_ID":     c.OAuth.ClientID,
		"MCP_SIGNIN_CLIENT_SECRET": c.OAuth.ClientSecret,
		"MCP_ACTOR_ISSUER":         c.Actor.Issuer,
		"MCP_ACTOR_SUBJECT":        c.Actor.Subject,
		"MCP_SERVICE_CODE":         c.Gateway.ServiceCode,
	} {
		if value == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	if len(c.Actor.KeyPEM) == 0 {
		return fmt.Errorf("MCP_ACTOR_KEY_PEM_BASE64 is required")
	}
	return nil
}

func normalizeRedisURL(raw, username, legacyUsername, password string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, "://") {
		raw = "redis://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid Redis URL")
	}
	if username == "" {
		username = legacyUsername
	}
	if username != "" {
		if password != "" {
			parsed.User = url.UserPassword(username, password)
		} else {
			parsed.User = url.User(username)
		}
	}
	return parsed.String(), nil
}

func decodeActorKey(get func(string) string) ([]byte, error) {
	value := get("MCP_ACTOR_KEY_PEM_BASE64")
	if value == "" {
		return nil, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(value), ""))
	if err != nil {
		return nil, fmt.Errorf("MCP_ACTOR_KEY_PEM_BASE64: decode failed: %w", err)
	}
	return decoded, nil
}

func first(get func(string) string, names ...string) string {
	for _, name := range names {
		if value := get(name); value != "" {
			return value
		}
	}
	return ""
}

func parsePositiveInt(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("must be a positive integer")
	}
	return parsed, nil
}

func parseDuration(value string, fallback time.Duration) (time.Duration, error) {
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("must be a positive duration")
	}
	return parsed, nil
}
