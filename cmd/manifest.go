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
	"encoding/json"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// Manifest mirrors capability-manifest.json. The file is generated from the
// command tree rather than hand-maintained, so the tree is the only place a
// command's capability is declared.
type Manifest struct {
	Version  int               `json:"version"`
	Engines  []string          `json:"engines"`
	Commands []ManifestCommand `json:"commands"`
}

// ManifestCommand is one entry: either a group (path + kind only) or a leaf
// command carrying the capability its CommandSpec declared.
type ManifestCommand struct {
	Path                 string            `json:"path"`
	Kind                 string            `json:"kind,omitempty"`
	Engines              []string          `json:"engines"`
	Plane                string            `json:"plane,omitempty"`
	Mutation             string            `json:"mutation,omitempty"`
	Resources            map[string]string `json:"resources,omitempty"`
	RequiresConfirmation *bool             `json:"requires_confirmation,omitempty"`
	Standalone           bool              `json:"standalone,omitempty"`
	Companion            *bool             `json:"companion,omitempty"`
}

// commandPathOf renders a command's space-separated path below the root.
func commandPathOf(command *cobra.Command) string {
	var parts []string
	for current := command; current != nil && current.Parent() != nil; current = current.Parent() {
		parts = append(parts, current.Name())
	}
	for left, right := 0, len(parts)-1; left < right; left, right = left+1, right-1 {
		parts[left], parts[right] = parts[right], parts[left]
	}
	return strings.Join(parts, " ")
}

// manifestEngine is the engine every command in this CLI targets.
const manifestEngine = "PostgreSQL"

// BuildManifest walks the command tree and renders the capability manifest.
// Entries are sorted by path so regeneration produces a stable file.
func BuildManifest(root *cobra.Command) Manifest {
	manifest := Manifest{Version: 1, Engines: []string{manifestEngine}}
	var walk func(*cobra.Command)
	walk = func(parent *cobra.Command) {
		for _, child := range parent.Commands() {
			if skipManifestCommand(child) {
				continue
			}
			path := commandPathOf(child)
			hasChildren := visibleChildren(child) > 0
			runnable := child.RunE != nil || child.Run != nil
			// A command that only groups children is a group. One that both
			// groups and runs (inspect db) is a command whose children are
			// listed separately.
			if hasChildren && !runnable {
				manifest.Commands = append(manifest.Commands, ManifestCommand{
					Path:    path,
					Kind:    "group",
					Engines: []string{manifestEngine},
				})
			} else {
				manifest.Commands = append(manifest.Commands, manifestLeaf(child, path))
			}
			if hasChildren {
				walk(child)
			}
		}
	}
	walk(root)
	sort.Slice(manifest.Commands, func(i, j int) bool {
		return manifest.Commands[i].Path < manifest.Commands[j].Path
	})
	return manifest
}

// skipManifestCommand reports whether cobra's own helpers and hidden commands
// should stay out of the manifest.
func skipManifestCommand(command *cobra.Command) bool {
	return command.Name() == "help" || command.Name() == "completion" || command.Hidden
}

// visibleChildren counts the children that would appear in the manifest.
func visibleChildren(command *cobra.Command) int {
	count := 0
	for _, child := range command.Commands() {
		if !skipManifestCommand(child) {
			count++
		}
	}
	return count
}

// manifestLeaf renders one leaf command from the spec it declared.
func manifestLeaf(cmd *cobra.Command, path string) ManifestCommand {
	return ManifestCommand{
		Path:     path,
		Kind:     "command",
		Engines:  []string{manifestEngine},
		Plane:    cmd.Annotations[annotationPlane],
		Mutation: cmd.Annotations[annotationMutation],
		Resources: map[string]string{
			"project":   cmd.Annotations[annotationResourceProject],
			"workspace": cmd.Annotations[annotationResourceWorkspace],
			"branch":    cmd.Annotations[annotationResourceBranch],
			"compute":   cmd.Annotations[annotationResourceCompute],
		},
		RequiresConfirmation: boolPtr(cmd.Annotations[annotationRequiresConfirmation] == "true"),
		Standalone:           true,
		Companion:            boolPtr(false),
	}
}

func boolPtr(value bool) *bool { return &value }

// EncodeManifest renders the manifest exactly as it is stored on disk: two
// space indentation, no HTML escaping, and a trailing newline.
func EncodeManifest(manifest Manifest) ([]byte, error) {
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(body, '\n'), nil
}

// ManifestPathHint is used in test failures and generator output so a drift
// report tells the reader how to regenerate the file.
const ManifestPathHint = "capability-manifest.json"
