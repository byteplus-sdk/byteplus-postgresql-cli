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

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

// TestSeedUsesWorkspaceIDNotProjectID guards the bug where `seed buckets`
// validated --project-id as a legacy Supabase project ref and then reused it as
// the workspace id, producing "Invalid project ref format".
func TestSeedUsesWorkspaceIDNotProjectID(t *testing.T) {
	root := newRootCmd()
	command, _, err := root.Find([]string{"seed", "buckets"})
	if err == nil {
		t.Fatalf("seed buckets should not be registered in the PostgreSQL CLI: %v", command)
	}

	// The equivalent PostgreSQL command is `db query`, which must scope to a
	// workspace and must not accept a project id as its target.
	query, _, err := root.Find([]string{"db", "query"})
	if err != nil {
		t.Fatalf("db query is not registered: %v", err)
	}
	if lookupFlag(query, "workspace-id") == nil {
		t.Fatal("db query must expose --workspace-id")
	}
	if lookupFlag(query, "project-ref") != nil {
		t.Fatal("db query must not accept a legacy --project-ref")
	}
}

// TestBranchesRequireWorkspaceID asserts the branch scope cannot be satisfied
// by a project id, which is the core confusion the typed context removes.
func TestBranchesRequireWorkspaceID(t *testing.T) {
	if err := (resources.ResourceContext{ProjectID: "project-1"}).Validate(resources.ResourceRequirement{
		Workspace: resources.Required,
	}); err == nil {
		t.Fatal("a project id satisfied the branch workspace requirement")
	}

	root := newRootCmd()
	command, _, err := root.Find([]string{"branches", "list"})
	if err != nil {
		t.Fatalf("branches list is not registered: %v", err)
	}
	if lookupFlag(command, "workspace-id") == nil {
		t.Fatal("branches list must expose --workspace-id")
	}
}

// TestDBQueryUsesWorkspaceIDAndOptionalBranchID pins the db query contract: a
// workspace is required, a branch defaults to the workspace's default branch.
func TestDBQueryUsesWorkspaceIDAndOptionalBranchID(t *testing.T) {
	if err := (resources.ResourceContext{WorkspaceID: "ws-1"}).Validate(resources.ResourceRequirement{
		Workspace: resources.Required,
		Branch:    resources.Optional,
	}); err != nil {
		t.Fatalf("workspace-only db query target rejected: %v", err)
	}

	root := newRootCmd()
	query, _, err := root.Find([]string{"db", "query"})
	if err != nil {
		t.Fatalf("db query is not registered: %v", err)
	}
	branchFlag := lookupFlag(query, "branch-id")
	if branchFlag == nil {
		t.Fatal("db query must expose --branch-id")
	}
	if branchFlag.Usage == "" {
		t.Fatal("db query --branch-id must document its default")
	}
}

// TestProjectListDoesNotRequireWorkspace pins that `projects list` addresses no
// workspace at all.
func TestProjectListDoesNotRequireWorkspace(t *testing.T) {
	if err := (resources.ResourceContext{}).Validate(resources.ResourceRequirement{
		Project:   resources.None,
		Workspace: resources.None,
		Branch:    resources.None,
		Compute:   resources.None,
	}); err != nil {
		t.Fatalf("projects list requirement rejected an empty target: %v", err)
	}

	root := newRootCmd()
	command, _, err := root.Find([]string{"projects", "list"})
	if err != nil {
		t.Fatalf("projects list is not registered: %v", err)
	}
	if lookupFlag(command, "workspace-id") != nil {
		t.Fatal("projects list must not expose --workspace-id")
	}
}

// TestWorkspaceScopedCommandsShareOneFlagContract checks that every command
// declaring a required workspace actually exposes the flag, so the manifest and
// the runtime cannot drift.
func TestWorkspaceScopedCommandsShareOneFlagContract(t *testing.T) {
	manifest := loadCapabilityManifest(t)
	root := newRootCmd()
	checked := 0
	for _, definition := range manifest.Commands {
		if definition.Kind == "group" || definition.Resources["workspace"] != string(resources.Required) {
			continue
		}
		command := commandAtPath(root, definition.Path)
		if command == nil {
			continue
		}
		if lookupFlag(command, "workspace-id") == nil {
			// `workspaces delete` deliberately takes its target positionally:
			// a destructive command must name what it destroys.
			if definition.Path == "workspaces delete" {
				continue
			}
			t.Fatalf("%s requires a workspace but exposes no --workspace-id", definition.Path)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no workspace-scoped command was checked")
	}
}

// TestEndpointsComputeRequirementIsWired pins that a command declaring an
// optional compute actually exposes --compute-id. `endpoints list` used to
// declare compute=none while its resolver filled in the branch's primary
// compute, so the manifest disagreed with the runtime and the value could not
// be overridden.
func TestEndpointsComputeRequirementIsWired(t *testing.T) {
	manifest := loadCapabilityManifest(t)
	var definition *capabilityDefinition
	for i := range manifest.Commands {
		if manifest.Commands[i].Path == "endpoints list" {
			definition = &manifest.Commands[i]
			break
		}
	}
	if definition == nil {
		t.Fatal("endpoints list is missing from the manifest")
	}
	if got := definition.Resources["compute"]; got != string(resources.Optional) {
		t.Fatalf("endpoints list declares compute=%q, want %q", got, resources.Optional)
	}

	root := newRootCmd()
	command := commandAtPath(root, "endpoints list")
	if command == nil {
		t.Fatal("endpoints list is not in the command tree")
	}
	if lookupFlag(command, "compute-id") == nil {
		t.Fatal("endpoints list declares compute=optional but exposes no --compute-id")
	}
}

// TestWorkspaceScopedCommandsDeclareProjectFilter pins that a command which
// routes through the workspace picker declares project as at least optional.
// AIDAP only uses ProjectName to filter workspace listings, so the manifest
// must not claim such a command ignores the project entirely.
func TestWorkspaceScopedCommandsDeclareProjectFilter(t *testing.T) {
	manifest := loadCapabilityManifest(t)
	checked := 0
	for _, definition := range manifest.Commands {
		level, ok := definition.Resources["project"]
		if !ok {
			continue
		}
		if definition.Resources["workspace"] == string(resources.None) {
			continue
		}
		// These commands treat the workspace as a plain query filter instead of
		// resolving it: `workspaces delete` names its target positionally so a
		// destructive call cannot inherit one, and `operations list` only
		// filters an operation log. Neither enumerates workspaces through the
		// picker, so neither consults the project.
		if definition.Path == "workspaces delete" || definition.Path == "operations list" {
			continue
		}
		if level == string(resources.None) {
			t.Fatalf("%s is workspace-scoped but declares project=none", definition.Path)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no workspace-scoped command was checked")
	}
}
