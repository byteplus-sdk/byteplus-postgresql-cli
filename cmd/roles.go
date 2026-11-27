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

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

var roleFields = []string{"AccountName", "AccountDesc", "BranchId", "CreateTime", "UpdateTime"}

// newRolesCmd manages a branch's database accounts (Postgres roles). Every
// command addresses a workspace plus the branch that holds the roles.
func newRolesCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "roles",
		Aliases: []string{"role", "accounts", "account"},
		Short:   "List branch roles and database accounts",
	}

	base := CommandSpec{
		Plane: PlaneControl,
		Resources: resources.ResourceRequirement{
			Project:   resources.Optional,
			Workspace: resources.Required,
			Branch:    resources.Optional,
		},
	}
	addSpecCommands(cmd, []specCommand{
		{newRolesListCmd(rolesScope), base.withMutation(MutationReadOnly)},
		{newRolesCreateCmd(rolesScope), base.withMutation(MutationWriteCapable)},
		{newRolesDeleteCmd(rolesScope), base.withMutation(MutationDestructive).withConfirmation()},
		{newRolesResetPasswordCmd(rolesScope), base.withMutation(MutationWriteCapable)},
	})
	return cmd
}

type roleScope func(*cobra.Command) (*byteplus.Client, resources.ResourceContext, error)

// rolesScope resolves the workspace and branch a role command addresses. An
// empty --branch-id falls back to the workspace's default branch.
func rolesScope(cmd *cobra.Command) (*byteplus.Client, resources.ResourceContext, error) {
	g := fromCtx(cmd)
	client, err := g.NewVolcClient(cmd.Context())
	if err != nil {
		return nil, resources.ResourceContext{}, err
	}
	workspaceID, _ := cmd.Flags().GetString("workspace-id")
	branchID, _ := cmd.Flags().GetString("branch-id")
	picked, err := pickWorkspaceForCommand(cmd.Context(), client, g.ProjectID, workspaceID)
	if err != nil {
		return nil, resources.ResourceContext{}, err
	}
	target, err := newResourceResolver(client).Resolve(cmd.Context(), resources.ResolveInput{
		ProjectID:   g.ProjectID,
		WorkspaceID: picked,
		BranchID:    branchID,
	}, resources.ResourceRequirement{
		Project:   resources.Optional,
		Workspace: resources.Required,
		Branch:    resources.Optional,
	})
	return client, target, err
}
func newRolesListCmd(scope roleScope) *cobra.Command {
	var (
		search string
		paging listPagination
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List roles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			page, err := paging.page(cmd)
			if err != nil {
				return err
			}
			result, err := client.DescribeDBAccounts(cmd.Context(), byteplus.DescribeDBAccountsParams{
				WorkspaceID: target.WorkspaceID, BranchID: target.BranchID, Search: search, Limit: page.Limit, Offset: page.Offset,
			})
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.Accounts, roleFields, result.Total, "roles")
		},
	}
	cmd.Flags().StringVar(&search, "search", "", "Filter roles by name")
	paging.bind(cmd, "roles")
	return cmd
}

func newRolesCreateCmd(scope roleScope) *cobra.Command {
	var createName, password, description string
	cmd := &cobra.Command{
		Use:   "create --name <name> --password <password>",
		Short: "Create a PostgreSQL role",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			account, err := client.CreateDBAccount(cmd.Context(), byteplus.CreateDBAccountParams{
				WorkspaceID: target.WorkspaceID, BranchID: target.BranchID, AccountName: createName, Password: password, Description: description,
			})
			if err != nil {
				return err
			}
			warnDescriptionDropped(cmd, description, account.AccountDesc, "role")
			return g.Writer().WriteItem(account, roleFields)
		},
	}
	cmd.Flags().StringVar(&createName, "name", "", "Role name (required)")
	cmd.Flags().StringVar(&password, "password", "", "Role password (required)")
	cmd.Flags().StringVar(&description, "description", "", "Role description")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}

func newRolesDeleteCmd(scope roleScope) *cobra.Command {
	var deleteYes bool
	cmd := &cobra.Command{
		Use: "delete <role-name>", Aliases: []string{"rm"},
		Short: "Delete a PostgreSQL role", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			if !deleteYes {
				if err := confirmDestructiveAction(cmd, args[0], fmt.Sprintf("Delete role %q? This operation cannot be undone.", args[0]), "delete"); err != nil {
					return err
				}
			}
			if err := client.DeleteDBAccount(cmd.Context(), target.WorkspaceID, target.BranchID, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Role %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&deleteYes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newRolesResetPasswordCmd(scope roleScope) *cobra.Command {
	var resetPassword string
	cmd := &cobra.Command{
		Use:   "reset-password <role-name> --password <password>",
		Short: "Reset a PostgreSQL role password", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			if err := client.ResetDBAccountPassword(cmd.Context(), target.WorkspaceID, target.BranchID, args[0], resetPassword); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Role %s password reset\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&resetPassword, "password", "", "New role password (required)")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}
