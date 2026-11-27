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
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

var (
	branchFields       = []string{"BranchName", "BranchId", "BranchStatus", "Default", "Protected", "Archived", "InitSource", "CreateTime", "UpdateTime"}
	branchDetailFields = []string{"BranchName", "BranchId", "WorkspaceId", "BranchStatus", "Default", "Protected", "Archived", "InitSource", "CreationSource", "StartParentTime", "CreateTime", "UpdateTime"}
)

// newBranchesCmd manages a workspace's branches. Every leaf addresses the same
// resource levels, so one base spec is paired with each command's mutation.
func newBranchesCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "branches",
		Aliases: []string{"branch"},
		Short:   "Manage workspace branches",
	}

	base := CommandSpec{
		Plane:     PlaneControl,
		Resources: resources.ResourceRequirement{Project: resources.Optional, Workspace: resources.Required},
	}
	children := []specCommand{
		{newBranchesListCmd(branchesScope), base.withMutation(MutationReadOnly)},
		{newBranchesGetCmd(branchesScope), base.withMutation(MutationReadOnly)},
		{newBranchesDefaultCmd(branchesScope), base.withMutation(MutationReadOnly)},
		{newBranchesChildrenCmd(branchesScope), base.withMutation(MutationReadOnly)},
		{newBranchesCreateCmd(branchesScope), base.withMutation(MutationWriteCapable)},
		{newBranchesUpdateCmd(branchesScope), base.withMutation(MutationWriteCapable)},
		{newBranchesDeleteCmd(branchesScope), base.withMutation(MutationDestructive).withConfirmation()},
		{newBranchesRestartCmd(branchesScope), base.withMutation(MutationWriteCapable)},
		{newBranchesSetDefaultCmd(branchesScope), base.withMutation(MutationWriteCapable)},
		{newBranchesRestoreWindowCmd(branchesScope), base.withMutation(MutationReadOnly)},
		{newBranchesRestorableCmd(branchesScope), base.withMutation(MutationReadOnly)},
		{newBranchesRestoreCmd(branchesScope), base.withMutation(MutationWriteCapable)},
		{newBranchesDiffCmd(branchesScope), base.withMutation(MutationWriteCapable)},
	}
	addSpecCommands(cmd, children)
	return cmd
}

func newBranchesDiffCmd(resolve workspaceResolver) *cobra.Command {
	var sourceBranch, sourceDatabase, sourceSchema, targetBranch, targetDatabase, targetSchema string
	var force bool
	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Compare schemas between two branches",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			values := map[string]string{
				"source-branch-id": sourceBranch, "source-database-name": sourceDatabase,
				"source-schema-name": sourceSchema, "target-branch-id": targetBranch,
				"target-database-name": targetDatabase, "target-schema-name": targetSchema,
			}
			for name, value := range values {
				if strings.TrimSpace(value) == "" {
					return fmt.Errorf("--%s is required", name)
				}
			}
			jobID, err := client.CreateSchemaDiff(cmd.Context(), byteplus.CreateSchemaDiffParams{
				WorkspaceID: target.WorkspaceID, SourceBranchID: sourceBranch,
				SourceDatabaseName: sourceDatabase, SourceSchemaName: sourceSchema,
				TargetBranchID: targetBranch, TargetDatabaseName: targetDatabase,
				TargetSchemaName: targetSchema, ForceReCompare: force,
			})
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(map[string]string{"SchemaDiffJobId": jobID}, []string{"SchemaDiffJobId"})
		},
	}
	cmd.Flags().StringVar(&sourceBranch, "source-branch-id", "", "Source branch ID (required)")
	cmd.Flags().StringVar(&sourceDatabase, "source-database-name", "", "Source database name (required)")
	cmd.Flags().StringVar(&sourceSchema, "source-schema-name", "", "Source schema name (required)")
	cmd.Flags().StringVar(&targetBranch, "target-branch-id", "", "Target branch ID (required)")
	cmd.Flags().StringVar(&targetDatabase, "target-database-name", "", "Target database name (required)")
	cmd.Flags().StringVar(&targetSchema, "target-schema-name", "", "Target schema name (required)")
	cmd.Flags().BoolVar(&force, "force-recompare", false, "Force a fresh schema comparison")
	return cmd
}

type workspaceResolver func(*cobra.Command) (resources.ResourceContext, error)

// branchesScope resolves the workspace a branch command addresses. Branch
// commands never address a branch implicitly, so only the workspace level is
// resolved here. The flag is declared by each leaf command.
func branchesScope(cmd *cobra.Command) (resources.ResourceContext, error) {
	g := fromCtx(cmd)
	workspaceID, err := cmd.Flags().GetString("workspace-id")
	if err != nil {
		return resources.ResourceContext{}, err
	}
	client, err := g.NewVolcClient(cmd.Context())
	if err != nil {
		return resources.ResourceContext{}, err
	}
	picked, err := pickWorkspaceForCommand(cmd.Context(), client, g.ProjectID, workspaceID)
	if err != nil {
		return resources.ResourceContext{}, err
	}
	return newResourceResolver(client).Resolve(cmd.Context(), resources.ResolveInput{
		ProjectID:   g.ProjectID,
		WorkspaceID: picked,
	}, resources.ResourceRequirement{
		Project:   resources.Optional,
		Workspace: resources.Required,
	})
}

func newBranchesListCmd(resolve workspaceResolver) *cobra.Command {
	var (
		search string
		paging listPagination
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List branches in a workspace",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			page, err := paging.page(cmd)
			if err != nil {
				return err
			}
			params := byteplus.DescribeBranchesParams{WorkspaceID: target.WorkspaceID, Search: search, Limit: page.Limit, Offset: page.Offset}
			result, err := client.DescribeBranches(cmd.Context(), params)
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.Branches, branchFields, result.Total, "branches")
		},
	}
	cmd.Flags().StringVar(&search, "search", "", "Filter branches by name")
	paging.bind(cmd, "branches")
	return cmd
}

func newBranchesGetCmd(resolve workspaceResolver) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get <branch-id>",
		Short: "Get a branch by id",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			result, err := client.DescribeBranchDetail(cmd.Context(), target.WorkspaceID, args[0])
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(result.Branch, branchDetailFields)
		},
	}
	return cmd
}

func newBranchesDefaultCmd(resolve workspaceResolver) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "default",
		Short: "Show the workspace's default branch",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			result, err := client.DescribeDefaultBranch(cmd.Context(), target.WorkspaceID)
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(result.Branch, branchFields)
		},
	}
	return cmd
}

func newBranchesChildrenCmd(resolve workspaceResolver) *cobra.Command {
	var (
		parentID string
		paging   listPagination
	)
	cmd := &cobra.Command{
		Use:   "children --parent-branch-id <branch-id>",
		Short: "List child branches of a parent branch",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			if parentID == "" {
				return fmt.Errorf("--parent-branch-id is required")
			}
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			page, err := paging.page(cmd)
			if err != nil {
				return err
			}
			result, err := client.DescribeChildBranches(cmd.Context(), byteplus.DescribeChildBranchesParams{
				WorkspaceID: target.WorkspaceID, ParentID: parentID, Limit: page.Limit, Offset: page.Offset,
			})
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.Branches, branchFields, result.Total, "branches")
		},
	}
	cmd.Flags().StringVar(&parentID, "parent-branch-id", "", "Parent branch ID (required)")
	cmd.Flags().StringVar(&parentID, "parent-id", "", "Deprecated alias for --parent-branch-id")
	_ = cmd.Flags().MarkHidden("parent-id")
	paging.bind(cmd, "branches")
	return cmd
}

func newBranchesCreateCmd(resolve workspaceResolver) *cobra.Command {
	var (
		name       string
		parentID   string
		parentTime string
	)
	cmd := &cobra.Command{
		Use:     "create --name <name>",
		Short:   "Create a branch",
		Args:    cobra.NoArgs,
		Example: "byteplus-postgresql-cli branches create --workspace-id ws-xxx --name feature-a",
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			if name == "" {
				return fmt.Errorf("--name is required")
			}
			if err := validateBranchName(name); err != nil {
				return err
			}
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			result, err := client.CreateBranch(cmd.Context(), byteplus.CreateBranchParams{
				WorkspaceID: target.WorkspaceID, Name: name, ParentID: parentID, ParentTime: parentTime,
			})
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(result.NormalizedBranch(), branchDetailFields)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Branch name")
	cmd.Flags().StringVar(&parentID, "parent-id", "", "Parent branch id (defaults to the default branch)")
	cmd.Flags().StringVar(&parentTime, "parent-time", "", "Point-in-time on the parent to branch from (RFC3339)")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func validateBranchName(name string) error {
	if err := validateWorkspaceName(name); err != nil {
		return fmt.Errorf("branch name %q must be 2-64 characters and contain only letters, digits, Chinese characters, '-' and '_'", name)
	}
	return nil
}

func newBranchesUpdateCmd(resolve workspaceResolver) *cobra.Command {
	var (
		name      string
		protected string
	)
	cmd := &cobra.Command{
		Use:   "update <branch-id> [--name <new-name>] [--protected true|false]",
		Short: "Rename a branch or change branch protection",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			if !cmd.Flags().Changed("name") && !cmd.Flags().Changed("protected") {
				return fmt.Errorf("specify --name and/or --protected")
			}
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			var protectedValue *bool
			if cmd.Flags().Changed("protected") {
				value, err := strconv.ParseBool(protected)
				if err != nil {
					return fmt.Errorf("--protected must be true or false")
				}
				protectedValue = &value
			}
			result, err := client.UpdateBranch(cmd.Context(), byteplus.UpdateBranchParams{
				WorkspaceID: target.WorkspaceID, BranchID: args[0], Name: changedString(cmd, "name", name), Protected: protectedValue,
			})
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(result.Branch, branchDetailFields)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "New branch name")
	cmd.Flags().StringVar(&protected, "protected", "", "Set branch protection to true or false")
	return cmd
}

func changedString(cmd *cobra.Command, name, value string) *string {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	return &value
}

func newBranchesDeleteCmd(resolve workspaceResolver) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <branch-id>",
		Aliases: []string{"rm"},
		Short:   "Delete a branch",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			if !yes {
				summary := fmt.Sprintf("Delete branch %q? This operation cannot be undone.", args[0])
				if err := confirmDestructiveAction(cmd, args[0], summary, "delete"); err != nil {
					return err
				}
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			if _, err := client.DeleteBranch(cmd.Context(), target.WorkspaceID, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Branch %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newBranchesRestartCmd(resolve workspaceResolver) *cobra.Command {
	var computeIDs []string
	cmd := &cobra.Command{
		Use:   "restart <branch-id>",
		Short: "Restart a branch's computes",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			if _, err := client.RestartBranch(cmd.Context(), byteplus.RestartBranchParams{
				WorkspaceID: target.WorkspaceID, BranchID: args[0], ComputeIDs: computeIDs,
			}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Branch %s restarting\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&computeIDs, "compute-id", nil, "Restart only these compute ids (repeatable)")
	return cmd
}

func newBranchesSetDefaultCmd(resolve workspaceResolver) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set-default <branch-id>",
		Short: "Set a branch as the workspace's default",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			result, err := client.SetAsDefaultBranch(cmd.Context(), target.WorkspaceID, args[0])
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(result.Branch, branchDetailFields)
		},
	}
	return cmd
}

func newBranchesRestoreWindowCmd(resolve workspaceResolver) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "restore-window <branch-id>",
		Short: "Show a branch's point-in-time restore window",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			window, err := client.GetRestoreWindow(cmd.Context(), target.WorkspaceID, args[0])
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(window, []string{"BranchId", "WindowSizeSeconds", "BranchCreateTime", "StartTime", "EndTime"})
		},
	}
	return cmd
}

func newBranchesRestorableCmd(resolve workspaceResolver) *cobra.Command {
	var (
		atTime string
		search string
		paging listPagination
	)
	cmd := &cobra.Command{
		Use:   "restorable",
		Short: "List branches restorable at a point in time",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(atTime) == "" {
				return fmt.Errorf("--time is required")
			}
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			page, err := paging.page(cmd)
			if err != nil {
				return err
			}
			result, err := client.DescribeRestorableBranches(cmd.Context(), byteplus.DescribeRestorableBranchesParams{
				WorkspaceID: target.WorkspaceID, Time: atTime, Search: search, Limit: page.Limit, Offset: page.Offset,
			})
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.Branches, branchFields, result.Total, "branches")
		},
	}
	cmd.Flags().StringVar(&atTime, "time", "", "Point in time to check (RFC3339)")
	cmd.Flags().StringVar(&search, "search", "", "Filter branches by name")
	paging.bind(cmd, "branches")
	return cmd
}

func newBranchesRestoreCmd(resolve workspaceResolver) *cobra.Command {
	var (
		atTime         string
		sourceBranchID string
	)
	cmd := &cobra.Command{
		Use:   "restore <branch-id>",
		Short: "Restore a branch to a point in time",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(atTime) == "" && strings.TrimSpace(sourceBranchID) == "" {
				return fmt.Errorf("restore requires --time <RFC3339> or --source-branch-id <branch-id>")
			}
			g := fromCtx(cmd)
			target, err := resolve(cmd)
			if err != nil {
				return err
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			result, err := client.BranchRestore(cmd.Context(), byteplus.BranchRestoreParams{
				WorkspaceID: target.WorkspaceID, BranchID: args[0], Time: atTime, SourceBranchID: sourceBranchID,
			})
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(result, []string{"WorkspaceId", "BranchId", "SourceBranchId", "Time", "BackupBranchId"})
		},
	}
	cmd.Flags().StringVar(&atTime, "time", "", "Point in time to restore to (RFC3339)")
	cmd.Flags().StringVar(&sourceBranchID, "source-branch-id", "", "Source branch to restore data from")
	return cmd
}
