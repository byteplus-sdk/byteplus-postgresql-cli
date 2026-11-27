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

var databaseFields = []string{"DatabaseName", "DatabaseOwner", "DatabaseDesc", "BranchId", "CreateTime", "UpdateTime"}

// newDatabasesCmd manages the logical databases inside a branch. Every command
// addresses a workspace plus the branch that holds the database.
func newDatabasesCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "databases",
		Aliases: []string{"database"},
		Short:   "Manage branch databases",
	}

	base := CommandSpec{
		Plane: PlaneControl,
		Resources: resources.ResourceRequirement{
			Project:   resources.Optional,
			Workspace: resources.Required,
			Branch:    resources.Optional,
		},
	}
	list := newDatabasesListCmd(databasesScope)
	create := newDatabasesCreateCmd(databasesScope)
	del := newDatabasesDeleteCmd(databasesScope)
	addSpecCommands(cmd, []specCommand{
		{list, base.withMutation(MutationReadOnly)},
		{create, base.withMutation(MutationWriteCapable)},
		{del, base.withMutation(MutationDestructive).withConfirmation()},
	})
	return cmd
}

type databaseScope func(*cobra.Command) (*byteplus.Client, resources.ResourceContext, error)

// databasesScope resolves the workspace and branch a database command addresses.
// An empty --branch-id falls back to the workspace's default branch.
func databasesScope(cmd *cobra.Command) (*byteplus.Client, resources.ResourceContext, error) {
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

func newDatabasesListCmd(scope databaseScope) *cobra.Command {
	var (
		search string
		paging listPagination
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List databases",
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
			result, err := client.DescribeDatabases(cmd.Context(), byteplus.DescribeDatabasesParams{
				WorkspaceID: target.WorkspaceID, BranchID: target.BranchID, Search: search, Limit: page.Limit, Offset: page.Offset,
			})
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.Databases, databaseFields, result.Total, "databases")
		},
	}
	cmd.Flags().StringVar(&search, "search", "", "Filter databases by name")
	paging.bind(cmd, "databases")
	return cmd
}

func newDatabasesCreateCmd(scope databaseScope) *cobra.Command {
	var name, desc, roleName string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a database",
		Args:  cobra.NoArgs,
		Long:  "Create a database using the branch's default database owner. Pass --role-name to choose a different branch role as the database owner.",
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			accounts, err := client.DescribeDBAccounts(cmd.Context(), byteplus.DescribeDBAccountsParams{
				WorkspaceID: target.WorkspaceID,
				BranchID:    target.BranchID,
			})
			if err != nil {
				return err
			}
			owner, err := selectDatabaseOwner(cmd, accounts.Accounts, roleName)
			if err != nil {
				return err
			}
			db, err := client.CreateDatabase(cmd.Context(), byteplus.CreateDatabaseParams{
				WorkspaceID: target.WorkspaceID, BranchID: target.BranchID, DatabaseName: name, Owner: owner, Description: desc,
			})
			if err != nil {
				return err
			}
			warnDescriptionDropped(cmd, desc, db.DatabaseDesc, "database")
			return g.Writer().WriteItem(db, databaseFields)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Database name")
	cmd.Flags().StringVar(&desc, "description", "", "Database description")
	cmd.Flags().StringVar(&roleName, "role-name", "", "Database owner role (defaults to the only role on the branch)")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newDatabasesDeleteCmd(scope databaseScope) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <name>",
		Aliases: []string{"rm", "drop"},
		Short:   "Delete a database",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			databases, err := client.DescribeDatabases(cmd.Context(), byteplus.DescribeDatabasesParams{
				WorkspaceID: target.WorkspaceID, BranchID: target.BranchID,
			})
			if err != nil {
				return err
			}
			if err := ensureNotLastDatabase(databases, args[0], yes); err != nil {
				return err
			}
			if !yes {
				summary := fmt.Sprintf("Delete database %q? This operation cannot be undone.", args[0])
				if err := confirmDestructiveAction(cmd, args[0], summary, "delete"); err != nil {
					return err
				}
			}
			if err := client.DropDatabase(cmd.Context(), target.WorkspaceID, target.BranchID, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Database %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

// ensureNotLastDatabase refuses to delete a branch's only database. The gateway
// allows it, but the branch then has no database at all: `databases list` returns
// nothing and both connection-string and db query fail with "branch has no
// databases", so the branch is unusable until a database is created again.
func ensureNotLastDatabase(databases byteplus.DescribeDatabasesResult, target string, confirmed bool) error {
	names := make([]string, 0, len(databases.Databases))
	for _, database := range databases.Databases {
		names = append(names, database.DatabaseName)
	}
	// Only refuse when the branch reports exactly the database being deleted.
	// An empty or differently-named listing means the caller is deleting
	// something this page did not show; let the gateway decide.
	if len(names) != 1 || names[0] != target {
		return nil
	}
	if confirmed {
		return nil
	}
	return fmt.Errorf("database %q is the only database on this branch; deleting it would leave the branch unusable (pass --yes to delete it anyway)", target)
}

// warnDescriptionDropped tells the caller when a requested description did not
// survive creation. The AIDAP gateway accepts DatabaseDesc/AccountDesc but does
// not persist them, so the resource comes back with an empty description; there
// is no modify action to set it afterwards. Without this notice the command
// looks successful while the description is silently lost.
func warnDescriptionDropped(cmd *cobra.Command, requested, actual, kind string) {
	if strings.TrimSpace(requested) == "" || strings.TrimSpace(actual) != "" {
		return
	}
	fmt.Fprintf(cmd.ErrOrStderr(),
		"Warning: the %s was created but its description was not saved; the AIDAP gateway does not persist descriptions on create and there is no modify action to set one afterwards.\n",
		kind)
}

func resolveDatabaseOwner(accounts []byteplus.DBAccount) (string, error) {
	return resolveSingleAccount(accounts)
}

func selectDatabaseOwner(cmd *cobra.Command, accounts []byteplus.DBAccount, explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		for _, account := range accounts {
			if account.AccountName == explicit {
				return explicit, nil
			}
		}
		return "", fmt.Errorf("role %q not found on branch; run `roles list` to inspect available roles", explicit)
	}
	if len(accounts) == 0 {
		return "", fmt.Errorf("branch has no roles; create a role first with `roles create`")
	}
	if !interactiveTarget() {
		if len(accounts) == 1 {
			return accounts[0].AccountName, nil
		}
		return "", fmt.Errorf("branch has multiple roles; pass --role-name in non-interactive mode")
	}
	items := make([]promptItem, 0, len(accounts))
	for _, account := range accounts {
		items = append(items, promptItem{
			summary: account.AccountName,
			details: account.AccountDesc,
		})
	}
	return promptList(cmd.Context(), "选择数据库 Owner", items)
}
