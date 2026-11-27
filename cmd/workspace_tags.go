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
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

func newWorkspaceTagsCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{Use: "tags", Short: "Manage workspace tags"}
	base := CommandSpec{
		Plane: PlaneControl,
		Resources: resources.ResourceRequirement{
			Project:   resources.Optional,
			Workspace: resources.Required,
		},
	}
	addSpecCommands(cmd, []specCommand{
		{newTagsListCmd(), base.withMutation(MutationReadOnly)},
		{newTagsAddCmd(), base.withMutation(MutationWriteCapable)},
		{newTagsRemoveCmd(), base.withMutation(MutationWriteCapable)},
	})
	return cmd
}

func newTagsListCmd() *cobra.Command {
	var paging listPagination
	cmd := &cobra.Command{
		Use: "list", Short: "List workspace tags", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := resolveTagsTarget(cmd)
			if err != nil {
				return err
			}
			workspace, err := client.DescribeWorkspaceDetail(cmd.Context(), target.WorkspaceID)
			if err != nil {
				return err
			}
			items, total, err := paginateLocal(paging, cmd, workspace.Tags)
			if err != nil {
				return err
			}
			return paging.write(cmd, fromCtx(cmd), items, []string{"Key", "Value"}, total, "tags")
		},
	}
	paging.bind(cmd, "tags")
	return cmd
}

func newTagsAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "add --tag key=value", Short: "Add workspace tags", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			values, _ := cmd.Flags().GetStringSlice("tag")
			tags, err := parseWorkspaceTags(values)
			if err != nil {
				return err
			}
			client, target, err := resolveTagsTarget(cmd)
			if err != nil {
				return err
			}
			if err := client.AddWorkspaceTags(cmd.Context(), target.WorkspaceID, tags); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Workspace tags added")
			return nil
		},
	}
	cmd.Flags().StringSlice("tag", nil, "Tag key=value (repeatable)")
	return cmd
}

func newTagsRemoveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "remove --key <key>", Short: "Remove workspace tags", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			keys, _ := cmd.Flags().GetStringSlice("key")
			if len(keys) == 0 {
				return fmt.Errorf("--key is required")
			}
			client, target, err := resolveTagsTarget(cmd)
			if err != nil {
				return err
			}
			if err := client.RemoveWorkspaceTags(cmd.Context(), target.WorkspaceID, keys); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Workspace tags removed")
			return nil
		},
	}
	cmd.Flags().StringSlice("key", nil, "Tag key to remove (repeatable)")
	return cmd
}

func parseWorkspaceTags(values []string) ([]byteplus.WorkspaceTag, error) {
	tags := make([]byteplus.WorkspaceTag, 0, len(values))
	for _, raw := range values {
		parts := strings.SplitN(raw, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			return nil, fmt.Errorf("--tag must use key=value, got %q", raw)
		}
		tags = append(tags, byteplus.WorkspaceTag{Key: strings.TrimSpace(parts[0]), Value: parts[1]})
	}
	return tags, nil
}

// resolveTagsTarget resolves the workspace level for tag commands.
func resolveTagsTarget(cmd *cobra.Command) (*byteplus.Client, resources.ResourceContext, error) {
	g := fromCtx(cmd)
	client, err := g.NewVolcClient(cmd.Context())
	if err != nil {
		return nil, resources.ResourceContext{}, err
	}
	workspaceID, _ := cmd.Flags().GetString("workspace-id")
	picked, err := pickWorkspaceForCommand(cmd.Context(), client, g.ProjectID, workspaceID)
	if err != nil {
		return nil, resources.ResourceContext{}, err
	}
	target, err := newResourceResolver(client).Resolve(cmd.Context(), resources.ResolveInput{
		ProjectID:   g.ProjectID,
		WorkspaceID: picked,
	}, resources.ResourceRequirement{
		Project:   resources.Optional,
		Workspace: resources.Required,
	})
	return client, target, err
}
