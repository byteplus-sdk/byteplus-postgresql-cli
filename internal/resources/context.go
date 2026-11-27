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

// Package resources models the BytePlus AIDAP resource hierarchy this CLI
// addresses: project -> workspace -> branch -> compute. Each level has its own
// typed field so a workspace id can never be passed where a project id is
// expected.
package resources

import (
	"fmt"
	"strings"
)

// ResourceContext is the resolved target of one command invocation. The zero
// value means "no resource selected".
type ResourceContext struct {
	ProjectID   string
	WorkspaceID string
	BranchID    string
	ComputeID   string
}

func (r ResourceContext) HasProject() bool { return strings.TrimSpace(r.ProjectID) != "" }
func (r ResourceContext) HasWorkspace() bool {
	return strings.TrimSpace(r.WorkspaceID) != ""
}
func (r ResourceContext) HasBranch() bool  { return strings.TrimSpace(r.BranchID) != "" }
func (r ResourceContext) HasCompute() bool { return strings.TrimSpace(r.ComputeID) != "" }

// Requirement describes whether a level must be present. The values are the
// same strings the capability manifest uses, so the manifest and the runtime
// check cannot drift apart.
type Requirement string

const (
	Required Requirement = "required"
	Optional Requirement = "optional"
	None     Requirement = "none"
)

// ResourceRequirement is the per-command declaration of which levels the
// command addresses. A zero value addresses nothing: an undeclared level is
// treated as None, so forgetting to list a level can never make a command
// resolve a resource it does not use.
type ResourceRequirement struct {
	Project   Requirement
	Workspace Requirement
	Branch    Requirement
	Compute   Requirement
}

// addressed reports whether the level participates in resolution at all.
func addressed(requirement Requirement) bool {
	return requirement == Required || requirement == Optional
}

// Validate reports the first required level that is missing. Levels marked
// Optional or None are never an error here; resolving them is the Resolver's
// job.
func (r ResourceContext) Validate(requirement ResourceRequirement) error {
	levels := []struct {
		field       string
		flag        string
		value       string
		requirement Requirement
	}{
		{"project_id", "project-id", r.ProjectID, requirement.Project},
		{"workspace_id", "workspace-id", r.WorkspaceID, requirement.Workspace},
		{"branch_id", "branch-id", r.BranchID, requirement.Branch},
		{"compute_id", "compute-id", r.ComputeID, requirement.Compute},
	}
	for _, level := range levels {
		if level.requirement != Required || strings.TrimSpace(level.value) != "" {
			continue
		}
		return fmt.Errorf("missing required resource: %s (pass --%s)", level.field, level.flag)
	}
	return nil
}
