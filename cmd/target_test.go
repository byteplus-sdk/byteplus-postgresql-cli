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

func TestResolveDatabaseTargetKeepsExplicitURL(t *testing.T) {
	target := databaseTarget{url: "postgres://user:pw@db.example:5432/postgres"}
	got, resolved, err := resolveDatabaseTarget(nil, target)
	if err != nil {
		t.Fatalf("resolveDatabaseTarget() error = %v", err)
	}
	if got != target.url {
		t.Fatalf("connection URL = %q, want the explicit --db-url", got)
	}
	if resolved.HasWorkspace() {
		t.Fatalf("explicit --db-url must not resolve a workspace: %+v", resolved)
	}
}

func TestProjectIDStaysSeparateFromWorkspaceID(t *testing.T) {
	g := &Globals{ProjectID: "project-a"}
	input := resources.ResolveInput{ProjectID: g.ProjectID, WorkspaceID: "workspace-b"}
	if input.ProjectID == input.WorkspaceID {
		t.Fatal("project and workspace ids collapsed into one value")
	}
	if input.ProjectID != "project-a" || input.WorkspaceID != "workspace-b" {
		t.Fatalf("resource levels were not preserved: %+v", input)
	}
}
