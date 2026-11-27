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
	"strings"
	"testing"
)

// TestResolveListProjectMergesFlagSpellings pins that the global --project-id
// and the command-local --project-name address the same AIDAP field.
func TestResolveListProjectMergesFlagSpellings(t *testing.T) {
	cases := []struct {
		name        string
		projectID   string
		projectName string
		want        string
		wantErr     bool
	}{
		{name: "project id only", projectID: "project-a", want: "project-a"},
		{name: "project name only", projectName: "project-a", want: "project-a"},
		{name: "both agree", projectID: "project-a", projectName: "project-a", want: "project-a"},
		{name: "both conflict", projectID: "project-a", projectName: "project-b", wantErr: true},
		{name: "neither", want: ""},
		{name: "whitespace only", projectID: "  ", projectName: " ", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveListProject(tc.projectID, tc.projectName)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("resolveListProject() = %q, want an error", got)
				}
				if !strings.Contains(err.Error(), "different projects") {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveListProject() error = %v", err)
			}
			if got != tc.want {
				t.Fatalf("resolveListProject() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestWorkspacesListAcceptsProjectID pins that the global flag is usable on the
// command that filters by project, so --project-id is not decorative.
func TestWorkspacesListAcceptsProjectID(t *testing.T) {
	root := newRootCmd()
	list, _, err := root.Find([]string{"workspaces", "list"})
	if err != nil {
		t.Fatalf("workspaces list is not registered: %v", err)
	}
	if lookupFlag(list, "project-id") == nil {
		t.Fatal("workspaces list must expose the global --project-id")
	}
	if lookupFlag(list, "project-name") == nil {
		t.Fatal("workspaces list must keep --project-name")
	}
}
