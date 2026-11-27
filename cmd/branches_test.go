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

func TestBranchesChildrenUsesExplicitRequiredParentBranchFlag(t *testing.T) {
	cmd := newBranchesChildrenCmd(func(*cobra.Command) (resources.ResourceContext, error) {
		t.Fatal("workspace resolver should not run without the required parent branch")
		return resources.ResourceContext{}, nil
	})

	if flag := cmd.Flags().Lookup("parent-branch-id"); flag == nil {
		t.Fatal("children should define --parent-branch-id")
	} else {
		if flag.Usage != "Parent branch ID (required)" {
			t.Fatalf("parent-branch-id usage = %q", flag.Usage)
		}
	}

	legacy := cmd.Flags().Lookup("parent-id")
	if legacy == nil || !legacy.Hidden {
		t.Fatal("--parent-id should remain as a hidden compatibility alias")
	}

	cmd.SetArgs(nil)
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "--parent-branch-id is required") {
		t.Fatalf("missing parent branch error = %v", err)
	}
}

func TestBranchesChildrenHelpUsesParentBranchFlag(t *testing.T) {
	cmd := newBranchesChildrenCmd(func(*cobra.Command) (resources.ResourceContext, error) {
		return resources.ResourceContext{}, nil
	})
	var output strings.Builder
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	help := output.String()
	if !strings.Contains(help, "--parent-branch-id string") ||
		!strings.Contains(help, "Parent branch ID (required)") {
		t.Fatalf("children help does not explain the required flag:\n%s", help)
	}
	if strings.Contains(help, "--parent-id") {
		t.Fatalf("children help should not foreground the deprecated flag:\n%s", help)
	}
}

// TestBranchLeafCommandsDeclareWorkspaceFlag pins that every branch leaf
// declares --workspace-id itself instead of inheriting one from the parent
// command. The flag therefore shows up in that command's own help.
func TestBranchLeafCommandsDeclareWorkspaceFlag(t *testing.T) {
	parent := newBranchesCmd(defaultProviderContext())
	if parent.PersistentFlags().Lookup("workspace-id") != nil {
		t.Fatal("branches must not declare --workspace-id as a persistent flag")
	}

	leaves := 0
	for _, child := range parent.Commands() {
		if child.Flags().Lookup("workspace-id") == nil {
			t.Fatalf("%s does not declare --workspace-id", child.Name())
		}
		if child.InheritedFlags().Lookup("workspace-id") != nil {
			t.Fatalf("%s inherits --workspace-id instead of declaring it", child.Name())
		}
		leaves++
	}
	if leaves == 0 {
		t.Fatal("branches has no leaf commands")
	}
}
