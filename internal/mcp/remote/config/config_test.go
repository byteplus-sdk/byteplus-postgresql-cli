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

package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func baseEnv() map[string]string {
	return map[string]string{
		"MCP_PUBLIC_URL":           "https://mcp.example.com/mcp",
		"MCP_OUR_ISSUER":           "https://mcp.example.com",
		"MCP_SIGNIN_BASE_URL":      "https://signin.byteplus.com",
		"MCP_SIGNIN_CLIENT_ID":     "client",
		"MCP_SIGNIN_CLIENT_SECRET": "secret",
		"MCP_ACTOR_ISSUER":         "https://mcp.example.com/oauth",
		"MCP_ACTOR_SUBJECT":        "mcp.agent",
		"MCP_ACTOR_KEY_PEM_BASE64": "cGVt",
		"MCP_SERVICE_CODE":         "aidap",
	}
}

func load(values map[string]string) (Config, error) {
	return LoadFrom(func(name string) string { return values[name] })
}

func TestLoadFromBuildsTypedConfig(t *testing.T) {
	values := baseEnv()
	values["PORT"] = "8000"
	values["MCP_OAUTH_STORE"] = "redis"
	values["REDIS_ADDRESS"] = "redis.example:6379"
	values["REDIS_USERNAME"] = "user name"
	values["REDIS_PASSWORD"] = "p@ss:word"
	values["WORKSPACE_REF"] = "workspace-1"
	values["MCP_SERVICE_CODE"] = "aidap"
	values["MCP_SESSION_TIMEOUT"] = "90s"

	cfg, err := load(values)
	require.NoError(t, err)
	require.Equal(t, 8000, cfg.Runtime.Port)
	require.Equal(t, 90*time.Second, cfg.Runtime.SessionTimeout)
	require.Equal(t, "workspace-1", cfg.Scope.WorkspaceRef)
	require.Equal(t, "aidap", cfg.Gateway.ServiceCode)
	require.Equal(t, "redis://user%20name:p%40ss%3Aword@redis.example:6379", cfg.Redis.URL)
	require.Equal(t, DefaultRedisPrefix, cfg.Redis.Prefix)
}

func TestLoadFromDefaultsSigninBaseURL(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "memory"
	delete(values, "MCP_SIGNIN_BASE_URL")

	cfg, err := load(values)
	require.NoError(t, err)
	require.Equal(t, "https://signin.byteplus.com", cfg.OAuth.SigninBaseURL)
}

func TestLoadFromRequiresExplicitStore(t *testing.T) {
	values := baseEnv()
	_, err := load(values)
	require.ErrorContains(t, err, "MCP_OAUTH_STORE is required")
}

func TestLoadFromRejectsRedisWithoutURL(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "redis"
	_, err := load(values)
	require.ErrorContains(t, err, "REDIS_URL is required when MCP_OAUTH_STORE=redis")
}

func TestLoadFromAcceptsMemoryStoreWithoutRedis(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "memory"
	cfg, err := load(values)
	require.NoError(t, err)
	require.Equal(t, "memory", cfg.Redis.Store)
	require.Empty(t, cfg.Redis.URL)
}

func TestLoadFromRejectsUnknownStore(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "postgres"
	_, err := load(values)
	require.ErrorContains(t, err, "MCP_OAUTH_STORE must be redis or memory")
}

func TestLoadFromRequiresSigninAndActorSettings(t *testing.T) {
	// MCP_SIGNIN_BASE_URL is intentionally absent: it defaults to the BytePlus
	// Signin endpoint, so only the values that cannot be defaulted are required.
	for _, missing := range []string{
		"MCP_SIGNIN_CLIENT_ID", "MCP_SIGNIN_CLIENT_SECRET",
		"MCP_ACTOR_ISSUER", "MCP_ACTOR_SUBJECT", "MCP_ACTOR_KEY_PEM_BASE64",
		"MCP_SERVICE_CODE",
	} {
		values := baseEnv()
		values["MCP_OAUTH_STORE"] = "memory"
		delete(values, missing)
		_, err := load(values)
		require.ErrorContains(t, err, missing+" is required", missing)
	}
}

func TestLoadFromRejectsHTTPPublicURL(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "memory"
	values["MCP_PUBLIC_URL"] = "http://mcp.example.com/mcp"
	_, err := load(values)
	require.ErrorContains(t, err, "MCP_PUBLIC_URL must be an absolute HTTPS URL")
}

func TestLoadFromRejectsPublicURLWithoutMCPPath(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "memory"
	values["MCP_PUBLIC_URL"] = "https://mcp.example.com/other"
	_, err := load(values)
	require.ErrorContains(t, err, "MCP_PUBLIC_URL must end with /mcp")
}

func TestLoadFromAcceptsWhitespaceInActorKeyBase64(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "memory"
	values["MCP_ACTOR_KEY_PEM_BASE64"] = "cG\nVt"
	cfg, err := load(values)
	require.NoError(t, err)
	require.Equal(t, []byte("pem"), cfg.Actor.KeyPEM)
}

func TestLoadFromRejectsInvalidPort(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "memory"
	values["PORT"] = "not-a-port"
	_, err := load(values)
	require.ErrorContains(t, err, "PORT")
}

func TestLoadFromRejectsInvalidSessionTimeout(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "memory"
	values["MCP_SESSION_TIMEOUT"] = "0s"
	_, err := load(values)
	require.ErrorContains(t, err, "MCP_SESSION_TIMEOUT")
}

func TestLoadFromRejectsBareRedisHostWithBadPort(t *testing.T) {
	values := baseEnv()
	values["MCP_OAUTH_STORE"] = "redis"
	values["REDIS_ADDRESS"] = "://bad url"
	_, err := load(values)
	require.ErrorContains(t, err, "Redis configuration")
}
