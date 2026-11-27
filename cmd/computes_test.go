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
	"io"
	"strings"
	"testing"
)

// runComputesCmd drives the real root command far enough to hit argument and
// flag validation. Every case here must fail before a gateway client is built,
// so no network or credentials are involved.
func runComputesCmd(t *testing.T, args ...string) error {
	t.Helper()
	cmd := newRootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetIn(strings.NewReader(""))
	cmd.SetArgs(append([]string{"--config-dir", t.TempDir()}, args...))
	return cmd.Execute()
}

func TestValidateComputeRole(t *testing.T) {
	for _, role := range []string{"Primary", "ReadOnly", "Analytic"} {
		if err := validateComputeRole(role); err != nil {
			t.Fatalf("validateComputeRole(%q) = %v, want nil", role, err)
		}
	}
	for _, role := range []string{"", "Bogus", "readonly", "Read-Only"} {
		err := validateComputeRole(role)
		if err == nil {
			t.Fatalf("validateComputeRole(%q) = nil, want an error", role)
		}
		if !strings.Contains(err.Error(), "--role must be") {
			t.Fatalf("validateComputeRole(%q) error = %q, want it to name --role", role, err)
		}
	}
}

// A branch already owns one Primary, so creating a compute must default to
// ReadOnly rather than to the role the platform always rejects.
func TestComputesCreateDefaultsToReadOnly(t *testing.T) {
	cmd := newComputesCmd(defaultProviderContext())
	create, _, err := cmd.Find([]string{"create"})
	if err != nil {
		t.Fatal(err)
	}
	flag := create.Flags().Lookup("role")
	if flag == nil {
		t.Fatal("computes create should expose --role")
	}
	if flag.DefValue != "ReadOnly" {
		t.Fatalf("--role default = %q, want %q", flag.DefValue, "ReadOnly")
	}
	if !strings.Contains(flag.Usage, "already has one Primary") {
		t.Fatalf("--role usage should warn that a branch already has a Primary, got %q", flag.Usage)
	}
}

func TestComputesCreateRejectsInvalidRole(t *testing.T) {
	err := runComputesCmd(t, "computes", "create", "--name", "replica", "--role", "Bogus")
	if err == nil || !strings.Contains(err.Error(), "--role must be") {
		t.Fatalf("error = %v, want it to reject the role before any API call", err)
	}
}

func TestComputesCreateValidatesComputeUnits(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "max above the 8x ratio",
			args:    []string{"--min-cu", "1", "--max-cu", "9"},
			wantErr: "may not exceed 8×",
		},
		{
			name:    "max below min",
			args:    []string{"--min-cu", "4", "--max-cu", "2"},
			wantErr: "greater than or equal to --min-cu",
		},
		{
			name:    "min above the maximum",
			args:    []string{"--min-cu", "100", "--max-cu", "200"},
			wantErr: "--min-cu must be between",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			args := append([]string{"computes", "create", "--name", "replica"}, c.args...)
			err := runComputesCmd(t, args...)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, c.wantErr)
			}
		})
	}
}

func TestComputesCreateAllowsOmittedComputeUnits(t *testing.T) {
	// Omitting both CU flags must not be rejected locally: the platform applies
	// its own defaults, so validation may only run when a flag was provided.
	cmd := newComputesCmd(defaultProviderContext())
	create, _, err := cmd.Find([]string{"create"})
	if err != nil {
		t.Fatal(err)
	}
	if create.Flags().Lookup("min-cu").DefValue != "0" || create.Flags().Lookup("max-cu").DefValue != "0" {
		t.Fatal("min-cu/max-cu should default to 0 so omission stays detectable")
	}
}
