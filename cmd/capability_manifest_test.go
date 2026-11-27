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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

type capabilityManifest struct {
	Version  int                    `json:"version"`
	Engines  []string               `json:"engines"`
	Commands []capabilityDefinition `json:"commands"`
}

type capabilityDefinition struct {
	Path                 string            `json:"path"`
	Kind                 string            `json:"kind"`
	Engines              []string          `json:"engines"`
	Plane                string            `json:"plane"`
	Mutation             string            `json:"mutation"`
	Resources            map[string]string `json:"resources"`
	RequiresConfirmation bool              `json:"requires_confirmation"`
	Standalone           bool              `json:"standalone"`
	Companion            bool              `json:"companion"`
}

func manifestFilePath(t *testing.T) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source file")
	}
	return filepath.Join(filepath.Dir(source), "..", ManifestPathHint)
}

func loadCapabilityManifest(t *testing.T) capabilityManifest {
	t.Helper()
	body, err := os.ReadFile(manifestFilePath(t))
	if err != nil {
		t.Fatalf("read capability manifest: %v", err)
	}
	var manifest capabilityManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		t.Fatalf("decode capability manifest: %v", err)
	}
	return manifest
}

func commandAtPath(root *cobra.Command, path string) *cobra.Command {
	current := root
	for _, part := range strings.Split(path, " ") {
		var next *cobra.Command
		for _, child := range current.Commands() {
			if child.Name() == part {
				next = child
				break
			}
		}
		if next == nil {
			return nil
		}
		current = next
	}
	return current
}

// lookupFlag finds a flag on the command itself or anywhere up its parent
// chain, which is where persistent resource flags live.
func lookupFlag(command *cobra.Command, name string) *pflag.Flag {
	if command == nil {
		return nil
	}
	if flag := command.Flags().Lookup(name); flag != nil {
		return flag
	}
	return command.InheritedFlags().Lookup(name)
}

func manifestCommandPaths(root *cobra.Command) map[string]bool {
	paths := make(map[string]bool)
	var walk func(*cobra.Command)
	walk = func(command *cobra.Command) {
		for _, child := range command.Commands() {
			if skipManifestCommand(child) {
				continue
			}
			paths[commandPathOf(child)] = true
			walk(child)
		}
	}
	walk(root)
	return paths
}

// TestManifestIsUpToDate is the generation gate: the committed file must match
// what the command tree produces. A mismatch means someone edited a command
// without regenerating, or hand-edited the manifest.
func TestManifestIsUpToDate(t *testing.T) {
	body, err := os.ReadFile(manifestFilePath(t))
	if err != nil {
		t.Fatalf("read capability manifest: %v", err)
	}
	generated, err := EncodeManifest(BuildManifest(newRootCmd()))
	if err != nil {
		t.Fatalf("encode manifest: %v", err)
	}
	if string(body) != string(generated) {
		t.Fatalf("%s is stale; run `make manifest` to regenerate it", ManifestPathHint)
	}
}

func TestCapabilityManifestCoversEveryCommand(t *testing.T) {
	manifest := loadCapabilityManifest(t)
	if manifest.Version != 1 {
		t.Fatalf("manifest version = %d, want 1", manifest.Version)
	}
	if len(manifest.Commands) == 0 {
		t.Fatal("manifest declares no commands")
	}

	root := newRootCmd()
	actual := manifestCommandPaths(root)
	declared := make(map[string]bool, len(manifest.Commands))
	for _, definition := range manifest.Commands {
		if definition.Path == "" {
			t.Fatal("manifest contains a command with an empty path")
		}
		if declared[definition.Path] {
			t.Fatalf("manifest declares %q twice", definition.Path)
		}
		declared[definition.Path] = true
		if commandAtPath(root, definition.Path) == nil {
			t.Fatalf("manifest declares %q, which is not in the command tree", definition.Path)
		}
	}

	for path := range actual {
		if !declared[path] {
			t.Fatalf("command %q is missing from the capability manifest", path)
		}
	}
}

func TestCapabilityManifestDeclaresValidResources(t *testing.T) {
	manifest := loadCapabilityManifest(t)
	allowed := []string{
		string(resources.Required),
		string(resources.Optional),
		string(resources.None),
	}
	for _, definition := range manifest.Commands {
		if definition.Kind == "group" {
			continue
		}
		for _, level := range []string{"project", "workspace", "branch", "compute"} {
			value, ok := definition.Resources[level]
			if !ok {
				t.Fatalf("%s does not declare its %s requirement", definition.Path, level)
			}
			if !containsString(allowed, value) {
				t.Fatalf("%s declares %s=%q, want one of %v", definition.Path, level, value, allowed)
			}
		}
		if !containsString([]string{PlaneControl, PlaneData, PlaneLocal}, definition.Plane) {
			t.Fatalf("%s declares plane=%q", definition.Path, definition.Plane)
		}
		if !containsString([]string{
			MutationReadOnly, MutationWriteCapable, MutationReversible, MutationDestructive,
		}, definition.Mutation) {
			t.Fatalf("%s declares mutation=%q", definition.Path, definition.Mutation)
		}
		if definition.RequiresConfirmation && definition.Mutation == MutationReadOnly {
			t.Fatalf("%s requires confirmation but is readonly", definition.Path)
		}
	}
}

// TestManifestResourceRequirementsMatchFlags checks each declared level against
// the flag the command actually exposes, so a spec cannot claim a level the
// command has no way to receive.
func TestManifestResourceRequirementsMatchFlags(t *testing.T) {
	manifest := loadCapabilityManifest(t)
	root := newRootCmd()

	for _, definition := range manifest.Commands {
		command := commandAtPath(root, definition.Path)
		if command == nil {
			t.Fatalf("manifest declares %q, which is not in the command tree", definition.Path)
		}
		if definition.Kind == "group" {
			continue
		}
		for level, flag := range map[string]string{
			"workspace": "workspace-id",
			"branch":    "branch-id",
			"compute":   "compute-id",
		} {
			if definition.Resources[level] == string(resources.None) {
				continue
			}
			if lookupFlag(command, flag) == nil {
				// `workspaces delete` takes its target positionally so a
				// destructive call can never inherit one from a flag default.
				if definition.Path == "workspaces delete" && flag == "workspace-id" {
					continue
				}
				t.Fatalf("%s declares %s=%s but exposes no --%s",
					definition.Path, level, definition.Resources[level], flag)
			}
		}
		if definition.Resources["project"] != string(resources.None) &&
			lookupFlag(command, "project-id") == nil {
			t.Fatalf("%s declares project=%s but exposes no --project-id",
				definition.Path, definition.Resources["project"])
		}
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
