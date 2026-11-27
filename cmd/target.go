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
	"context"
	"fmt"
	"os"

	"golang.org/x/term"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

const (
	nextPageChoice = "__next_page__"
	prevPageChoice = "__prev_page__"
)

func interactiveTarget() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// newResourceResolver builds a resolver over the command's AIDAP client. The
// client is created lazily by the caller so commands that only address a
// project never construct one.
func newResourceResolver(client *byteplus.Client) resources.Resolver {
	return resources.Resolver{Client: client}
}

// resolveResourceTarget resolves one command's resource levels: it validates
// what the command requires, fills in the workspace's default branch, and
// returns a typed context. Interactive pickers run before this call and hand
// their choice in as an explicit value; the resolver itself never prompts.
func resolveResourceTarget(ctx context.Context, g *Globals, input resources.ResolveInput, requirement resources.ResourceRequirement) (resources.ResourceContext, *byteplus.Client, error) {
	client, err := g.NewVolcClient(ctx)
	if err != nil {
		return resources.ResourceContext{}, nil, err
	}
	target, err := newResourceResolver(client).Resolve(ctx, input, requirement)
	if err != nil {
		return resources.ResourceContext{}, nil, err
	}
	return target, client, nil
}

// pickWorkspace runs the interactive workspace picker and returns the choice.
// It never writes the choice back to a shared variable: the caller owns the
// value for the duration of one command.
func pickWorkspace(ctx context.Context, client *byteplus.Client, projectID string) (string, error) {
	offset := 0
	for {
		result, err := client.ListWorkspaces(ctx, byteplus.ListWorkspacesParams{
			ProjectName: projectID,
			Limit:       byteplus.InteractiveListLimit,
			Offset:      offset,
		})
		if err != nil {
			return "", err
		}
		items := make([]promptItem, 0, len(result.Workspaces)+2)
		for _, workspace := range result.Workspaces {
			details := fmt.Sprintf("%s, %s", workspace.WorkspaceName, workspace.WorkspaceStatus)
			if workspace.ProjectName != "" {
				details += ", project " + workspace.ProjectName
			}
			items = append(items, promptItem{
				summary: workspace.WorkspaceID,
				details: details,
			})
		}
		addPagingItems(&items, "workspaces", offset, len(result.Workspaces), result.Total)
		title := pagedPromptTitle("Select a PostgreSQL workspace", "workspaces", offset, len(result.Workspaces), result.Total)
		choice, err := promptList(ctx, title, items)
		if err != nil {
			return "", err
		}
		switch choice {
		case nextPageChoice:
			offset += len(result.Workspaces)
		case prevPageChoice:
			offset -= byteplus.InteractiveListLimit
			if offset < 0 {
				offset = 0
			}
		default:
			return choice, nil
		}
	}
}

// pickWorkspaceForCommand fills a missing workspace id interactively. In a
// non-interactive run it returns the resolver's actionable error instead of
// blocking on a prompt.
func pickWorkspaceForCommand(ctx context.Context, client *byteplus.Client, projectID, workspaceID string) (string, error) {
	if workspaceID != "" || !interactiveTarget() {
		return workspaceID, nil
	}
	return pickWorkspace(ctx, client, projectID)
}

func addPagingItems(items *[]promptItem, noun string, offset, count, total int) {
	if offset > 0 {
		*items = append(*items, promptItem{
			summary: "Previous page",
			details: "Load the previous page of " + noun,
			value:   prevPageChoice,
		})
	}
	if count > 0 && offset+count < total {
		*items = append(*items, promptItem{
			summary: "Next page",
			details: "Load the next page of " + noun,
			value:   nextPageChoice,
		})
	}
}

func pagedPromptTitle(verb, noun string, offset, count, total int) string {
	if total == 0 {
		return fmt.Sprintf("No %s found:", noun)
	}
	return fmt.Sprintf("%s (showing %d-%d of %d; choose Next/Previous page to load more):",
		verb, offset+1, offset+count, total)
}
