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

package main

import (
	"testing"

	remoteconfig "github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/remote/config"
	"github.com/stretchr/testify/require"
)

func TestBuildStoreRejectsUnknownMode(t *testing.T) {
	_, err := buildStore(remoteconfig.Config{
		Redis: remoteconfig.RedisConfig{Store: "postgres"},
	})
	require.ErrorContains(t, err, "unsupported MCP_OAUTH_STORE")
}

func TestBuildStoreMemoryModeNeedsNoRedisURL(t *testing.T) {
	store, err := buildStore(remoteconfig.Config{
		Redis: remoteconfig.RedisConfig{Store: "memory"},
	})
	require.NoError(t, err)
	require.NotNil(t, store)
}

func TestBuildStoreRedisModeFailsWhenUnreachable(t *testing.T) {
	_, err := buildStore(remoteconfig.Config{
		Redis: remoteconfig.RedisConfig{Store: "redis", URL: "redis://127.0.0.1:1"},
	})
	require.ErrorContains(t, err, "Redis is unreachable")
}
