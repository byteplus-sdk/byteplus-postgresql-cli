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
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/pagination"
	"github.com/spf13/cobra"
)

func TestListPageOutputContainsPaginationMetadata(t *testing.T) {
	next := 10
	output := listPageOutput{
		Items:      []byteplus.Workspace{{WorkspaceID: "ws-1"}},
		Count:      1,
		Total:      32,
		Limit:      10,
		Offset:     0,
		NextOffset: &next,
	}
	data, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"count": float64(1), "total": float64(32), "limit": float64(10),
		"offset": float64(0), "next_offset": float64(10),
	} {
		if got[key] != want {
			t.Fatalf("%s = %v, want %v", key, got[key], want)
		}
	}
}

func TestParseListPaginationArgs(t *testing.T) {
	cmd := newWorkspacesListCmd()
	var limit, offset int
	if err := parseListPaginationArgs(cmd, []string{"offset", "10", "limit", "1"}, &limit, &offset); err != nil {
		t.Fatal(err)
	}
	if limit != 1 || offset != 10 {
		t.Fatalf("parsed pagination = limit %d, offset %d; want limit 1, offset 10", limit, offset)
	}
}

func TestParseListPaginationArgsRejectsUnknownArguments(t *testing.T) {
	cmd := newWorkspacesListCmd()
	var limit, offset int
	for _, args := range [][]string{
		{"foo", "1"},
		{"limit"},
		{"limit", "not-a-number"},
	} {
		if err := parseListPaginationArgs(cmd, args, &limit, &offset); err == nil {
			t.Fatalf("parseListPaginationArgs(%v) succeeded, want error", args)
		}
	}
}

func TestListPaginationContract(t *testing.T) {
	var paging listPagination
	cmd := &cobra.Command{Use: "list"}
	paging.bind(cmd, "resources")

	for _, name := range []string{"limit", "offset"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Fatalf("missing --%s", name)
		}
	}
	page, err := paging.page(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if page.Limit != pagination.DefaultLimit || page.Offset != 0 {
		t.Fatalf("default page = %+v", page)
	}
	if err := cmd.Flags().Set("limit", "0"); err != nil {
		t.Fatal(err)
	}
	page, err = paging.page(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if page.Limit != pagination.MaxLimit {
		t.Fatalf("explicit zero limit = %d, want %d", page.Limit, pagination.MaxLimit)
	}
}

func TestResourceListCommandsUseUnifiedPaginationFlags(t *testing.T) {
	root := newRootCmd()
	paths := [][]string{
		{"projects", "list"},
		{"workspaces", "list"},
		{"workspaces", "overview"},
		{"branches", "list"},
		{"branches", "children"},
		{"branches", "restorable"},
		{"operations", "list"},
		{"databases", "list"},
		{"roles", "list"},
		{"computes", "list"},
		{"endpoints", "list"},
		{"network", "vpcs", "list"},
		{"network", "subnets", "list"},
		{"tags", "list"},
		{"configure", "list"},
	}
	for _, path := range paths {
		name := strings.Join(path, " ")
		t.Run(name, func(t *testing.T) {
			command, _, err := root.Find(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, flag := range []string{"limit", "offset"} {
				if command.Flags().Lookup(flag) == nil {
					t.Fatalf("%s missing --%s", name, flag)
				}
			}
			if command.Flags().Lookup("page-size") != nil || command.Flags().Lookup("page-number") != nil {
				t.Fatalf("%s exposes legacy page-number pagination", name)
			}
			if command.Flags().Lookup("all") != nil {
				t.Fatalf("%s must not expose --all", name)
			}
		})
	}
}

func TestWriteListPageTableSummaryDoesNotDuplicateShowingLine(t *testing.T) {
	var out bytes.Buffer
	cmd := newWorkspacesCmd(defaultProviderContext())
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	g := &Globals{Output: "table"}
	if err := writeListPage(cmd, g, []byteplus.Workspace{
		{WorkspaceID: "ws-1", WorkspaceName: "demo"},
	}, workspaceFields, 2, 1, 0, "workspaces"); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Count(text, "Showing 1 of 2 workspaces") != 1 {
		t.Fatalf("summary was duplicated: %q", text)
	}
	if !strings.Contains(text, "Showing 1 of 2 workspaces (offset=0, limit=1). 1 remaining; use --offset 1 --limit 1 to fetch the next page.") {
		t.Fatalf("next-page guidance missing: %q", text)
	}
}

func TestWriteListPageDelimitedOutputHasNoSummary(t *testing.T) {
	for _, format := range []string{"csv", "tsv"} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			cmd := newWorkspacesCmd(defaultProviderContext())
			cmd.SetOut(&out)
			g := &Globals{Output: format}
			if err := writeListPage(cmd, g, []byteplus.Workspace{
				{WorkspaceID: "ws-1", WorkspaceName: "demo"},
			}, workspaceFields, 2, 1, 0, "workspaces"); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "Showing ") {
				t.Fatalf("delimited output contains pagination prose: %q", out.String())
			}
		})
	}
}

func TestWriteListSummaryDelimitedOutputHasNoSummary(t *testing.T) {
	for _, format := range []string{"csv", "tsv"} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			cmd := newWorkspacesCmd(defaultProviderContext())
			cmd.SetOut(&out)
			g := &Globals{Output: format}
			if err := writeListSummary(cmd, g, []byteplus.Workspace{
				{WorkspaceID: "ws-1", WorkspaceName: "demo"},
			}, workspaceFields, nil, "workspaces"); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "Showing ") {
				t.Fatalf("delimited output contains pagination prose: %q", out.String())
			}
		})
	}
}
