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

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

// TestApplyCommandSpecFillsDeclaredFlags pins that a spec's levels decide which
// resource flags a command exposes.
func TestApplyCommandSpecFillsDeclaredFlags(t *testing.T) {
	cases := []struct {
		name        string
		requirement resources.ResourceRequirement
		want        []string
		absent      []string
	}{
		{
			name:        "workspace and branch",
			requirement: resources.ResourceRequirement{Workspace: resources.Required, Branch: resources.Optional},
			want:        []string{"workspace-id", "branch-id"},
			absent:      []string{"compute-id"},
		},
		{
			name:        "workspace only",
			requirement: resources.ResourceRequirement{Workspace: resources.Required},
			want:        []string{"workspace-id"},
			absent:      []string{"branch-id", "compute-id"},
		},
		{
			name:        "compute addressed",
			requirement: resources.ResourceRequirement{Workspace: resources.Required, Compute: resources.Optional},
			want:        []string{"workspace-id", "compute-id"},
			absent:      []string{"branch-id"},
		},
		{
			name:        "no resource levels",
			requirement: resources.ResourceRequirement{},
			want:        nil,
			absent:      []string{"workspace-id", "branch-id", "compute-id"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{Use: "leaf"}
			ApplyCommandSpec(cmd, CommandSpec{
				Plane:     PlaneControl,
				Mutation:  MutationReadOnly,
				Resources: tc.requirement,
			})
			for _, name := range tc.want {
				if cmd.Flags().Lookup(name) == nil {
					t.Fatalf("declared level did not create --%s", name)
				}
			}
			for _, name := range tc.absent {
				if cmd.Flags().Lookup(name) != nil {
					t.Fatalf("undeclared level created --%s", name)
				}
			}
		})
	}
}

// TestApplyCommandSpecKeepsExistingFlag checks that a command which already
// defines a resource flag keeps its own usage text.
func TestApplyCommandSpecKeepsExistingFlag(t *testing.T) {
	cmd := &cobra.Command{Use: "leaf"}
	cmd.Flags().String("workspace-id", "", "custom usage")
	ApplyCommandSpec(cmd, CommandSpec{
		Plane:     PlaneControl,
		Mutation:  MutationReadOnly,
		Resources: resources.ResourceRequirement{Workspace: resources.Required},
	})
	if usage := cmd.Flags().Lookup("workspace-id").Usage; usage != "custom usage" {
		t.Fatalf("existing usage replaced: %q", usage)
	}
}

// TestApplyCommandSpecRendersUndeclaredLevelAsNone pins that a forgotten
// requirement field cannot be mistaken for a real level.
func TestApplyCommandSpecRendersUndeclaredLevelAsNone(t *testing.T) {
	cmd := &cobra.Command{Use: "leaf"}
	ApplyCommandSpec(cmd, CommandSpec{Plane: PlaneLocal, Mutation: MutationReadOnly})
	for _, key := range []string{
		annotationResourceProject,
		annotationResourceWorkspace,
		annotationResourceBranch,
		annotationResourceCompute,
	} {
		if got := cmd.Annotations[key]; got != string(resources.None) {
			t.Fatalf("%s = %q, want %q", key, got, resources.None)
		}
	}
}
