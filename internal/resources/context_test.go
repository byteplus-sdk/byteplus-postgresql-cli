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

package resources

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

type stubClient struct {
	defaultBranch byteplus.Branch
	branchErr     error
	primaryBranch string
	primaryID     string
	computeErr    error
	calls         []string
}

func (s *stubClient) DescribeDefaultBranch(_ context.Context, workspaceID string) (byteplus.DescribeDefaultBranchResult, error) {
	s.calls = append(s.calls, "branch:"+workspaceID)
	return byteplus.DescribeDefaultBranchResult{Branch: s.defaultBranch}, s.branchErr
}

func (s *stubClient) ResolvePrimaryDatabaseComputeID(_ context.Context, workspaceID, branchID string) (string, string, error) {
	s.calls = append(s.calls, "compute:"+workspaceID+"/"+branchID)
	return s.primaryBranch, s.primaryID, s.computeErr
}

func TestProjectAndWorkspaceIDsRemainSeparate(t *testing.T) {
	target := ResourceContext{ProjectID: "project-1", WorkspaceID: "workspace-1"}

	if err := target.Validate(ResourceRequirement{Project: Required, Workspace: Required}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if target.ProjectID != "project-1" || target.WorkspaceID != "workspace-1" {
		t.Fatalf("project and workspace ids were not kept apart: %+v", target)
	}

	// A workspace id must never satisfy the project requirement: that is the
	// exact confusion this type exists to prevent.
	err := (ResourceContext{WorkspaceID: "workspace-1"}).Validate(ResourceRequirement{Project: Required})
	if err == nil {
		t.Fatal("workspace id satisfied a project requirement")
	}
}

func TestValidateReportsMissingLevelWithItsOwnFlag(t *testing.T) {
	err := (ResourceContext{ProjectID: "project-1"}).Validate(ResourceRequirement{
		Project: Required, Workspace: Required,
	})
	if err == nil {
		t.Fatal("Validate() accepted a missing workspace")
	}
	if got := err.Error(); got != "missing required resource: workspace_id (pass --workspace-id)" {
		t.Fatalf("error = %q", got)
	}
}

func TestValidateIgnoresOptionalAndNoneLevels(t *testing.T) {
	if err := (ResourceContext{WorkspaceID: "workspace-1"}).Validate(ResourceRequirement{
		Project: None, Workspace: Required, Branch: Optional, Compute: None,
	}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

func TestProjectListDoesNotRequireWorkspace(t *testing.T) {
	client := &stubClient{}
	if _, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{}, ResourceRequirement{
		Project: None, Workspace: None, Branch: None, Compute: None,
	}); err != nil {
		t.Fatalf("project-only resolution failed: %v", err)
	}
	if len(client.calls) != 0 {
		t.Fatalf("project-only resolution hit the gateway: %v", client.calls)
	}
}

func TestBranchesRequireWorkspaceID(t *testing.T) {
	client := &stubClient{defaultBranch: byteplus.Branch{BranchID: "branch-1"}}
	_, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		ProjectID: "project-1",
	}, ResourceRequirement{Project: Required, Workspace: Required, Branch: Optional})
	if err == nil {
		t.Fatal("branch listing resolved without a workspace id")
	}
	if len(client.calls) != 0 {
		t.Fatalf("a missing workspace still reached the gateway: %v", client.calls)
	}
}

func TestResolveFillsWorkspaceDefaultBranch(t *testing.T) {
	client := &stubClient{defaultBranch: byteplus.Branch{BranchID: "branch-default"}}
	target, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		ProjectID: "project-1", WorkspaceID: "workspace-1",
	}, ResourceRequirement{Project: Required, Workspace: Required, Branch: Optional})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if target.BranchID != "branch-default" {
		t.Fatalf("BranchID = %q, want branch-default", target.BranchID)
	}
	if target.ProjectID != "project-1" || target.WorkspaceID != "workspace-1" {
		t.Fatalf("resolution rewrote a higher level: %+v", target)
	}
}

func TestResolveKeepsExplicitBranchAndSkipsLookup(t *testing.T) {
	client := &stubClient{defaultBranch: byteplus.Branch{BranchID: "branch-default"}}
	target, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		WorkspaceID: "workspace-1", BranchID: "branch-explicit",
	}, ResourceRequirement{Workspace: Required, Branch: Optional})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if target.BranchID != "branch-explicit" {
		t.Fatalf("BranchID = %q, want branch-explicit", target.BranchID)
	}
	if len(client.calls) != 0 {
		t.Fatalf("explicit branch still triggered a lookup: %v", client.calls)
	}
}

func TestResolvePropagatesDefaultBranchFailure(t *testing.T) {
	sentinel := errors.New("gateway down")
	client := &stubClient{branchErr: sentinel}
	_, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		WorkspaceID: "workspace-1",
	}, ResourceRequirement{Workspace: Required, Branch: Optional})
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want the gateway failure", err)
	}
}

func TestResolveRejectsWorkspaceWithoutDefaultBranch(t *testing.T) {
	client := &stubClient{defaultBranch: byteplus.Branch{}}
	_, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		WorkspaceID: "workspace-1",
	}, ResourceRequirement{Workspace: Required, Branch: Required})
	if err == nil {
		t.Fatal("resolved a required branch from an empty default branch")
	}
}

func TestResolveFillsPrimaryCompute(t *testing.T) {
	client := &stubClient{
		defaultBranch: byteplus.Branch{BranchID: "branch-1"},
		primaryBranch: "branch-1",
		primaryID:     "compute-1",
	}
	target, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		WorkspaceID: "workspace-1",
	}, ResourceRequirement{Workspace: Required, Branch: Optional, Compute: Optional})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if target.BranchID != "branch-1" || target.ComputeID != "compute-1" {
		t.Fatalf("resolved target = %+v", target)
	}
}

func TestResolveLeavesNoneLevelsUntouched(t *testing.T) {
	client := &stubClient{defaultBranch: byteplus.Branch{BranchID: "branch-default"}}
	target, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		WorkspaceID: "workspace-1",
	}, ResourceRequirement{Workspace: Required, Branch: None})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if target.BranchID != "" {
		t.Fatalf("BranchID = %q, want it left empty for a None requirement", target.BranchID)
	}
	if len(client.calls) != 0 {
		t.Fatalf("a None level triggered a lookup: %v", client.calls)
	}
}

func TestResolveProjectAndWorkspaceRejectEmpty(t *testing.T) {
	resolver := Resolver{Client: &stubClient{}}
	if _, err := resolver.ResolveProject("  "); err == nil {
		t.Fatal("ResolveProject() accepted an empty id")
	}
	if _, err := resolver.ResolveWorkspace("project-1", ""); err == nil {
		t.Fatal("ResolveWorkspace() accepted an empty id")
	}
	if got, err := resolver.ResolveProject(" project-1 "); err != nil || got != "project-1" {
		t.Fatalf("ResolveProject() = %q, %v", got, err)
	}
}

func TestContextAccessorsReflectPresence(t *testing.T) {
	target := ResourceContext{ProjectID: "p", WorkspaceID: "w"}
	if !target.HasProject() || !target.HasWorkspace() {
		t.Fatalf("accessors missed a set level: %+v", target)
	}
	if target.HasBranch() || target.HasCompute() {
		t.Fatalf("accessors reported an unset level: %+v", target)
	}
	if (ResourceContext{ProjectID: "  "}).HasProject() {
		t.Fatal("HasProject() accepted whitespace")
	}
}

// TestResolveTreatsProjectAsPureFilter pins the AIDAP contract: ProjectName is
// only an input to workspace listing and workspace creation, never a required
// field of a workspace-scoped call. A workspace id alone locates the resource,
// so passing a project must not add a lookup or reject the workspace.
func TestResolveTreatsProjectAsPureFilter(t *testing.T) {
	client := &stubClient{defaultBranch: byteplus.Branch{BranchID: "branch-1"}}
	target, err := (Resolver{Client: client}).Resolve(context.Background(), ResolveInput{
		ProjectID: "project-a", WorkspaceID: "workspace-1",
	}, ResourceRequirement{Project: Optional, Workspace: Required, Branch: Optional})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if target.ProjectID != "project-a" || target.WorkspaceID != "workspace-1" {
		t.Fatalf("project filter rewrote the target: %+v", target)
	}
	// Only the default-branch lookup is expected: the project must not trigger
	// an extra DescribeWorkspaceDetail call.
	for _, call := range client.calls {
		if !strings.HasPrefix(call, "branch:") {
			t.Fatalf("project filter triggered an extra gateway call: %v", client.calls)
		}
	}
}

func containsCall(calls []string, want string) bool {
	for _, call := range calls {
		if call == want {
			return true
		}
	}
	return false
}
