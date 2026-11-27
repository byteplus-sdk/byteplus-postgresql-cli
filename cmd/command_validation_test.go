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
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

func TestLeafCommandsRejectUnexpectedPositionalArguments(t *testing.T) {
	find := func(parent *cobra.Command, name string) *cobra.Command {
		t.Helper()
		for _, child := range parent.Commands() {
			if child.Name() == name {
				return child
			}
		}
		t.Fatalf("command %q not found under %q", name, parent.Name())
		return nil
	}

	tests := []struct {
		name string
		cmd  *cobra.Command
	}{
		{"workspaces list", newWorkspacesListCmd()},
		{"workspaces overview", newWorkspacesOverviewCmd()},
		{"branches list", newBranchesListCmd(func(*cobra.Command) (resources.ResourceContext, error) { return resources.ResourceContext{}, nil })},
		{"computes list", find(newComputesCmd(defaultProviderContext()), "list")},
		{"databases list", find(newDatabasesCmd(defaultProviderContext()), "list")},
		{"roles list", find(newRolesCmd(defaultProviderContext()), "list")},
		{"endpoints list", newEndpointsListCmd(defaultProviderContext())},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.cmd.Args(test.cmd, []string{"unexpected"})
			if err == nil || (!strings.Contains(err.Error(), "accepts 0 arg") &&
				!strings.Contains(err.Error(), "unexpected list argument") &&
				!strings.Contains(err.Error(), "unknown command")) {
				t.Fatalf("error = %v, want positional argument rejection", err)
			}
		})
	}
}

func TestRootCommandGroupsRejectUnknownSubcommands(t *testing.T) {
	for _, name := range []string{
		"projects", "workspaces", "branches", "operations", "configure",
		"db", "inspect", "databases", "roles", "computes", "endpoints",
		"network", "tags", "mcp",
	} {
		t.Run(name, func(t *testing.T) {
			root := newRootCmd()
			parent, _, err := root.Find([]string{name})
			if err != nil || parent == nil {
				t.Fatalf("%s is not registered: command=%v err=%v", name, parent, err)
			}
			for _, child := range parent.Commands() {
				if child.Name() == "typo" {
					t.Fatalf("%s unexpectedly registered typo child", name)
				}
			}
		})
	}
}
