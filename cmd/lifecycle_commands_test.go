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

func TestLifecycleCommandsAreRegistered(t *testing.T) {
	root := newRootCmd()
	for _, path := range [][]string{
		{"workspaces", "deletion-protection"},
		{"branches", "restore-window"},
		{"roles", "reset-password"},
	} {
		if command, _, err := root.Find(path); err != nil || command == nil {
			t.Fatalf("%v is not registered: command=%v err=%v", path, command, err)
		}
	}
}

func TestDeletionProtectionRequiresExactlyOneDirection(t *testing.T) {
	cmd := newWorkspacesDeletionProtectionCmd()
	cmd.SetArgs([]string{"--workspace-id", "ws-1"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "exactly one of --enable or --disable") {
		t.Fatalf("missing direction error = %v", err)
	}

	cmd = newWorkspacesDeletionProtectionCmd()
	cmd.SetArgs([]string{"--workspace-id", "ws-1", "--enable", "--disable"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected mutually exclusive direction flags to fail")
	}
}

func TestRestoreWindowRejectsMissingBranchBeforeResolvingWorkspace(t *testing.T) {
	cmd := newBranchesRestoreWindowCmd(func(*cobra.Command) (resources.ResourceContext, error) {
		t.Fatal("workspace resolver should not run before branch validation")
		return resources.ResourceContext{}, nil
	})
	cmd.SetArgs(nil)
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "accepts 1 arg") {
		t.Fatalf("missing branch error = %v", err)
	}
}

func TestResetPasswordRequiresRoleAndPassword(t *testing.T) {
	cmd := newRolesCmd(defaultProviderContext())
	cmd.SetArgs([]string{"reset-password", "user_admin"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "required flag") {
		t.Fatalf("missing password error = %v", err)
	}

	cmd = newRolesCmd(defaultProviderContext())
	cmd.SetArgs([]string{"reset-password", "--password", "secret"})
	err = cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "accepts 1 arg") {
		t.Fatalf("missing role error = %v", err)
	}
}
