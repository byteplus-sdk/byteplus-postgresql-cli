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
	"testing"
)

// These tests pin the argument forms the CLI promises. cobra resolves a
// subcommand name after stripping flags, so a flag written before the subcommand
// can consume the subcommand name as its value and leave the resolver on the
// parent command instead of the leaf.
//
// The canonical form puts resource flags after the subcommand:
//
//	byteplus-postgresql-cli branches list --workspace-id <id>
//
// That is the contract, and the form every help text and Skill example uses.
// Everything here runs offline: it resolves the command and parses flags
// without executing any handler, so no gateway is contacted.

func resolveForTest(t *testing.T, args ...string) (string, []string) {
	t.Helper()
	root := newRootCmd()
	root.SetArgs(args)
	command, rest, err := root.Find(args)
	if err != nil {
		t.Fatalf("Find(%v) = %v", args, err)
	}
	if command == nil {
		t.Fatalf("Find(%v) returned no command", args)
	}
	return command.Name(), rest
}

// TestResourceFlagAfterSubcommandIsCanonical pins the documented form:
// `branches list --workspace-id <id>` must resolve to the list leaf and parse.
func TestResourceFlagAfterSubcommandIsCanonical(t *testing.T) {
	args := []string{"branches", "list", "--workspace-id", "ws-canonical"}
	name, rest := resolveForTest(t, args...)
	if name != "list" {
		t.Fatalf("resolved to %q, want the list leaf", name)
	}
	if len(rest) == 0 || rest[0] != "--workspace-id" {
		t.Fatalf("remaining args = %v, want the workspace flag to reach the leaf parser", rest)
	}

	root := newRootCmd()
	root.SetArgs(args)
	leaf, leafArgs, err := root.Find(args)
	if err != nil {
		t.Fatalf("canonical form failed to resolve: %v", err)
	}
	if err := leaf.ParseFlags(leafArgs); err != nil {
		t.Fatalf("canonical form failed to parse on the leaf: %v", err)
	}
}

// TestGlobalFlagBeforeSubcommandStaysSupported pins the form the Skill
// documents: `--region ap-southeast-1 branches get ...`. Global flags precede
// the subcommand on purpose, so this form must keep resolving to the leaf.
func TestGlobalFlagBeforeSubcommandStaysSupported(t *testing.T) {
	name, _ := resolveForTest(t, "--region", "ap-southeast-1", "branches", "list")
	if name != "list" {
		t.Fatalf("resolved to %q, want the list leaf", name)
	}
}

// TestLeafFlagBeforeSubcommandIsNotAContract documents why resource flags belong
// after the subcommand. cobra strips a value-taking flag plus its argument before
// matching subcommands, so `branches --workspace-id ws list` happens to resolve
// while a boolean flag in the same position leaves the resolver on the parent.
// Neither form is promised; this test exists so a future change to flag
// ownership cannot silently turn the working-by-accident case into a supported
// interface.
func TestLeafFlagBeforeSubcommandIsNotAContract(t *testing.T) {
	t.Run("value flag consumes its argument and still resolves", func(t *testing.T) {
		name, _ := resolveForTest(t, "branches", "--workspace-id", "ws-prefixed", "list")
		if name != "list" {
			t.Fatalf("resolved to %q, want the list leaf", name)
		}
	})

	t.Run("missing value swallows the subcommand", func(t *testing.T) {
		// --workspace-id consumes "list", leaving no subcommand to match.
		name, rest := resolveForTest(t, "branches", "--workspace-id", "list")
		if name != "branches" {
			t.Fatalf("resolved to %q, want the parent command", name)
		}
		if len(rest) != 2 {
			t.Fatalf("remaining args = %v, want the flag and its swallowed value", rest)
		}
	})
}
