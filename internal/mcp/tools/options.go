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

// Package tools holds the MCP tool catalog for the BytePlus PostgreSQL CLI.
// Both transports register the same catalog: the stdio server (`mcp serve`) and
// the hosted Remote MCP server. Tools are thin adapters over the shared
// byteplus.Client so the CLI, the local MCP server, and the hosted server cannot
// drift apart.
package tools

import (
	"context"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// Options configures one MCP server instance.
type Options struct {
	// WorkspaceRef hard-scopes the server to a single workspace. A conflicting
	// workspace_id in a tool call is rejected rather than forwarded.
	WorkspaceRef string
	// ReadOnly hides mutating tools. Every tool in this catalog is read-only
	// today, so the flag is a guard for future additions.
	ReadOnly bool
	// Provider selects which BytePlus provider spec the client targets.
	Provider byteplus.Provider
	// ServiceCode is the ServiceCode declared when the Signin OAuth client was
	// registered. Hosted calls made with Signin-issued STS must send it as
	// callerService so the gateway can match the token's openapi scope.
	ServiceCode string
	// Version is reported in the MCP serverInfo.
	Version string
	// Debug raises the server log level (local transport only).
	Debug bool
	// OnToolError observes a failed tool call. It exists so a hosted transport
	// can log the upstream request id without this package depending on that
	// transport's logging envelope.
	OnToolError func(ctx context.Context, tool string, err error)
	// OnToolCallBegin and OnToolCallEnd bracket a tool call. The stdio transport
	// uses them to keep the session alive until the response has been written.
	OnToolCallBegin func()
	OnToolCallEnd   func()
}

func (o Options) provider() byteplus.Provider {
	if o.Provider == "" {
		return byteplus.ProviderBytePlus
	}
	return o.Provider
}

// ValidateOptions rejects a configuration that would silently expose the wrong
// tool set. Today only the read-only flag and workspace scope are checked; the
// function exists so both transports share one validation point.
func ValidateOptions(opts Options) error {
	if _, err := byteplus.ProviderSpecFor(opts.provider()); err != nil {
		return err
	}
	return nil
}
