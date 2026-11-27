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

package cli

import (
	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/local"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/mcp/tools"
)

func newMCPCmd(ctx ProviderContext) *cobra.Command {
	var workspace string
	var readOnly bool
	serve := &cobra.Command{
		Use:   "serve",
		Short: "Start the PostgreSQL MCP server over stdio",
		Long: `Start a Model Context Protocol server that exposes BytePlus PostgreSQL CLI
capabilities as MCP tools over stdio.

An MCP client (Claude, Cursor, Trae, ...) spawns this command and communicates
over stdin/stdout. stdout carries the JSON-RPC stream only; logs go to stderr.

Authentication is not required to start the server: a client launches it during
setup and expects the stdio handshake to complete first. Credential and region
errors are returned when an individual tool needs to call the BytePlus API.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return local.Serve(cmd.Context(), tools.Options{
				WorkspaceRef: firstNonEmpty(workspace, ""),
				ReadOnly:     readOnly,
				Provider:     ctx.Provider,
				Version:      Version,
			})
		},
	}
	serve.Flags().StringVar(&workspace, "workspace-id", "", "Hard-scope tools to one workspace")
	serve.Flags().BoolVar(&readOnly, "read-only", false, "Expose only read-only tools; currently all bundled tools are read-only")
	ApplyCommandSpec(serve, CommandSpec{Plane: PlaneLocal, Mutation: MutationReadOnly})
	cmd := &cobra.Command{Use: "mcp", Short: "Model Context Protocol server for PostgreSQL"}
	cmd.AddCommand(serve)
	return cmd
}
