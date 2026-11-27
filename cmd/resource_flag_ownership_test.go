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
)

// resourceFlagNames are the flags that select a resource level. They belong to
// the command that resolves that level, never to a shared parent.
var resourceFlagNames = []string{"workspace-id", "branch-id", "compute-id"}

// TestResourceFlagsAreDeclaredByLeaves pins the registration contract: a command
// declares the resource flags it needs, and no group pushes them down through
// persistent flags. Declaring them locally keeps each flag in that command's own
// help section and stops a group from advertising levels its children do not
// resolve.
func TestResourceFlagsAreDeclaredByLeaves(t *testing.T) {
	root := newRootCmd()

	var walk func(parent *cobra.Command)
	walk = func(parent *cobra.Command) {
		for _, name := range resourceFlagNames {
			if parent.PersistentFlags().Lookup(name) != nil {
				t.Fatalf("%s declares --%s as a persistent flag; let each leaf declare it",
					commandPathOf(parent), name)
			}
		}
		for _, child := range parent.Commands() {
			if skipManifestCommand(child) {
				continue
			}
			if len(child.Commands()) == 0 {
				for _, name := range resourceFlagNames {
					if flag := child.InheritedFlags().Lookup(name); flag != nil {
						t.Fatalf("%s inherits --%s from a parent; the leaf must declare it",
							commandPathOf(child), name)
					}
				}
			}
			walk(child)
		}
	}
	walk(root)
}

// TestResourceFlagsMatchDeclaredLevels checks that a leaf only exposes a resource
// flag when its spec declares that level, so help text cannot advertise a level
// the command never resolves.
func TestResourceFlagsMatchDeclaredLevels(t *testing.T) {
	root := newRootCmd()
	checked := 0
	// `mcp serve --workspace-id` hard-scopes a long-running server process. It
	// never resolves a resource for one request, so its flag is not a resource
	// selector and its spec rightly declares no levels.
	exempt := map[string]bool{"mcp serve": true}
	var walk func(*cobra.Command)
	walk = func(parent *cobra.Command) {
		for _, child := range parent.Commands() {
			if skipManifestCommand(child) {
				continue
			}
			if len(child.Commands()) == 0 && !exempt[commandPathOf(child)] {
				for level, name := range map[string]string{
					"workspace": "workspace-id",
					"branch":    "branch-id",
					"compute":   "compute-id",
				} {
					declared := child.Annotations[resourceAnnotationKey(level)]
					// A flag of another type is a filter, not a resource
					// selector: `branches restart --compute-id` takes a slice of
					// compute ids to restart, not the compute it addresses.
					flag := child.Flags().Lookup(name)
					hasFlag := flag != nil && flag.Value.Type() == "string"
					if declared == "none" && hasFlag {
						t.Fatalf("%s declares %s=none but exposes --%s",
							commandPathOf(child), level, name)
					}
					if declared != "none" && declared != "" && !hasFlag {
						t.Fatalf("%s declares %s=%s but exposes no --%s",
							commandPathOf(child), level, declared, name)
					}
				}
				checked++
			}
			walk(child)
		}
	}
	walk(root)
	if checked == 0 {
		t.Fatal("no leaf command was checked")
	}
}

func resourceAnnotationKey(level string) string {
	switch level {
	case "workspace":
		return annotationResourceWorkspace
	case "branch":
		return annotationResourceBranch
	default:
		return annotationResourceCompute
	}
}
