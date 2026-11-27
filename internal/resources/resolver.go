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
	"fmt"
	"strings"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// ResolveInput is the raw selection one command received: explicit flags plus
// whatever a picker chose. It is intentionally the same shape as
// ResourceContext so the command layer can hand over its local flag variables
// without converting them into strings first.
type ResolveInput struct {
	ProjectID   string
	WorkspaceID string
	BranchID    string
	ComputeID   string
}

// Client is the subset of the BytePlus AIDAP client the resolver needs. It is
// an interface so resolution rules can be tested without a live gateway.
type Client interface {
	DescribeDefaultBranch(ctx context.Context, workspaceID string) (byteplus.DescribeDefaultBranchResult, error)
	ResolvePrimaryDatabaseComputeID(ctx context.Context, workspaceID, branchID string) (string, string, error)
}

// Resolver turns an explicit selection into a complete ResourceContext by
// filling in the documented defaults. It never prompts: interactive selection
// belongs to the command layer, which passes its choice in as an explicit
// value.
type Resolver struct {
	Client Client
}

// ResolveProject returns the project id unchanged. Projects have no implicit
// default, so an empty value is an error rather than a lookup.
func (r Resolver) ResolveProject(projectID string) (string, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return "", fmt.Errorf("no project selected\n\nRun:\n  byteplus-postgresql-cli projects list\n\nThen retry with:\n  --project-id <project-id>")
	}
	return projectID, nil
}

// ResolveWorkspace returns the workspace id unchanged. Workspaces have no
// implicit default either, and a workspace is never inferred from a project.
func (r Resolver) ResolveWorkspace(projectID, workspaceID string) (string, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return "", fmt.Errorf("no workspace selected\n\nRun:\n  byteplus-postgresql-cli workspaces list\n\nThen retry with:\n  --workspace-id <workspace-id>")
	}
	return workspaceID, nil
}

// ResolveBranch returns branchID when given, otherwise the workspace's default
// branch.
func (r Resolver) ResolveBranch(ctx context.Context, workspaceID, branchID string) (string, error) {
	branchID = strings.TrimSpace(branchID)
	if branchID != "" {
		return branchID, nil
	}
	result, err := r.Client.DescribeDefaultBranch(ctx, workspaceID)
	if err != nil {
		return "", fmt.Errorf("resolve default branch for workspace %s: %w", workspaceID, err)
	}
	branchID = strings.TrimSpace(result.Branch.BranchID)
	if branchID == "" {
		return "", fmt.Errorf("workspace %s has no default branch", workspaceID)
	}
	return branchID, nil
}

// ResolveCompute returns computeID when given, otherwise the branch's primary
// database compute.
func (r Resolver) ResolveCompute(ctx context.Context, workspaceID, branchID, computeID string) (string, error) {
	computeID = strings.TrimSpace(computeID)
	if computeID != "" {
		return computeID, nil
	}
	_, resolved, err := r.Client.ResolvePrimaryDatabaseComputeID(ctx, workspaceID, branchID)
	if err != nil {
		return "", fmt.Errorf("resolve primary compute for workspace %s branch %s: %w", workspaceID, branchID, err)
	}
	resolved = strings.TrimSpace(resolved)
	if resolved == "" {
		return "", fmt.Errorf("workspace %s branch %s has no primary compute", workspaceID, branchID)
	}
	return resolved, nil
}

// Resolve validates the requirement, then fills in every level the command
// asked for. Levels marked None are left exactly as supplied so a command that
// only addresses a project never triggers a workspace or branch lookup.
func (r Resolver) Resolve(ctx context.Context, input ResolveInput, requirement ResourceRequirement) (ResourceContext, error) {
	target := ResourceContext{
		ProjectID:   strings.TrimSpace(input.ProjectID),
		WorkspaceID: strings.TrimSpace(input.WorkspaceID),
		BranchID:    strings.TrimSpace(input.BranchID),
		ComputeID:   strings.TrimSpace(input.ComputeID),
	}
	if err := target.Validate(requirement); err != nil {
		// A missing workspace is the common case and has a concrete next step,
		// so report that instead of the generic level name.
		if requirement.Workspace == Required && !target.HasWorkspace() {
			if _, wsErr := r.ResolveWorkspace(target.ProjectID, target.WorkspaceID); wsErr != nil {
				return ResourceContext{}, wsErr
			}
		}
		return ResourceContext{}, err
	}
	if !addressed(requirement.Workspace) {
		return target, nil
	}
	if addressed(requirement.Branch) {
		branchID, err := r.ResolveBranch(ctx, target.WorkspaceID, target.BranchID)
		if err != nil {
			return ResourceContext{}, err
		}
		target.BranchID = branchID
	}
	if addressed(requirement.Compute) {
		computeID, err := r.ResolveCompute(ctx, target.WorkspaceID, target.BranchID, target.ComputeID)
		if err != nil {
			return ResourceContext{}, err
		}
		target.ComputeID = computeID
	}
	return target, nil
}
