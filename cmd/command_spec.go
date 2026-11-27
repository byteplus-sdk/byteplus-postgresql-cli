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
	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

// Command planes. A command either talks to the AIDAP control plane, to a
// branch's database over the data plane, or to local state only.
const (
	PlaneControl = "control"
	PlaneData    = "data"
	PlaneLocal   = "local"
)

// Command mutations. The set matches what the capability manifest records so a
// generated entry cannot carry a value the consumers do not understand.
const (
	MutationReadOnly     = "readonly"
	MutationWriteCapable = "write-capable"
	MutationReversible   = "reversible"
	MutationDestructive  = "destructive"
)

// Annotation keys. Command metadata lives in cobra annotations rather than
// extra fields so the command tree stays the single source of truth for both
// the runtime and the generated capability manifest.
const (
	annotationPlane                = "cli.plane"
	annotationMutation             = "cli.mutation"
	annotationRequiresConfirmation = "cli.requires_confirmation"
	annotationResourceProject      = "cli.resource.project"
	annotationResourceWorkspace    = "cli.resource.workspace"
	annotationResourceBranch       = "cli.resource.branch"
	annotationResourceCompute      = "cli.resource.compute"
)

// CommandSpec is one command's declared capability: which plane it touches,
// whether it mutates, which resource levels it addresses, and whether a
// destructive call needs confirmation.
type CommandSpec struct {
	Plane                string
	Mutation             string
	Resources            resources.ResourceRequirement
	RequiresConfirmation bool
}

// ApplyCommandSpec records the spec on the command and fills in the resource
// flags its declaration implies. A level the command already exposes keeps its
// existing flag and usage text, so groups can still describe the flag in their
// own words.
func ApplyCommandSpec(cmd *cobra.Command, spec CommandSpec) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[annotationPlane] = spec.Plane
	cmd.Annotations[annotationMutation] = spec.Mutation
	cmd.Annotations[annotationRequiresConfirmation] = boolAnnotation(spec.RequiresConfirmation)
	cmd.Annotations[annotationResourceProject] = requirementValue(spec.Resources.Project)
	cmd.Annotations[annotationResourceWorkspace] = requirementValue(spec.Resources.Workspace)
	cmd.Annotations[annotationResourceBranch] = requirementValue(spec.Resources.Branch)
	cmd.Annotations[annotationResourceCompute] = requirementValue(spec.Resources.Compute)

	fillResourceFlag(cmd, spec.Resources.Workspace, "workspace-id", "Workspace ID")
	fillResourceFlag(cmd, spec.Resources.Branch, "branch-id", "Branch ID (defaults to the workspace's default branch)")
	fillResourceFlag(cmd, spec.Resources.Compute, "compute-id", "Compute ID (defaults to the branch's primary database compute)")
}

// fillResourceFlag adds a flag for an addressed level. A `none` level never
// creates a flag: that is the assertion that the command does not address it.
func fillResourceFlag(cmd *cobra.Command, requirement resources.Requirement, name, usage string) {
	if requirement != resources.Required && requirement != resources.Optional {
		return
	}
	if cmd.Flags().Lookup(name) != nil {
		return
	}
	cmd.Flags().String(name, "", usage)
}

// specCommand pairs one command with the capability it declares. Groups build
// a slice of these so a command and its metadata are registered together.
type specCommand struct {
	Command *cobra.Command
	Spec    CommandSpec
}

// withMutation returns a copy of the spec carrying the given mutation. Copies
// keep a group's shared base spec reusable across many commands.
func (s CommandSpec) withMutation(mutation string) CommandSpec {
	s.Mutation = mutation
	return s
}

// withConfirmation returns a copy of the spec marked as needing confirmation.
func (s CommandSpec) withConfirmation() CommandSpec {
	s.RequiresConfirmation = true
	return s
}

// withSpec applies a spec to a command and returns it, so a constructor that
// builds and returns a literal in one statement can still declare its spec.
func withSpec(cmd *cobra.Command, spec CommandSpec) *cobra.Command {
	ApplyCommandSpec(cmd, spec)
	return cmd
}

// addSpecCommands applies each spec and registers the command on parent.
func addSpecCommands(parent *cobra.Command, children []specCommand) {
	commands := make([]*cobra.Command, 0, len(children))
	for _, child := range children {
		ApplyCommandSpec(child.Command, child.Spec)
		commands = append(commands, child.Command)
	}
	parent.AddCommand(commands...)
}

// requirementValue renders a level for the manifest. An undeclared level is
// "none" rather than an empty string, so a forgotten field can never be read as
// a real requirement.
func requirementValue(requirement resources.Requirement) string {
	if requirement == resources.Required || requirement == resources.Optional {
		return string(requirement)
	}
	return string(resources.None)
}

func boolAnnotation(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
