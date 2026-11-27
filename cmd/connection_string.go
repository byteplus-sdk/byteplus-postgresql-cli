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
	"net/url"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

func resolveConnection(ctx context.Context, client *byteplus.Client, workspaceID, branchID, computeID, database, account string) (byteplus.DBAccountConnection, error) {
	return client.ResolveConnection(ctx, byteplus.ResolveConnectionParams{
		WorkspaceID:  workspaceID,
		BranchID:     branchID,
		ComputeID:    computeID,
		DatabaseName: database,
		AccountName:  account,
	})
}

func resolveDatabaseAndAccount(databases []byteplus.Database, database, account string) (string, string, error) {
	return byteplus.SelectDatabaseAndAccount(databases, database, account)
}

func resolveSingleAccount(accounts []byteplus.DBAccount) (string, error) {
	return byteplus.SelectSingleAccount(accounts)
}

func newConnectionStringCmd(ctx ProviderContext) *cobra.Command {
	var (
		workspaceID, branchID, computeID, database, account string
		reveal, masked                                      bool
	)
	cmd := &cobra.Command{
		Use:     "connection-string [branch-id]",
		Aliases: []string{"cs"},
		Short:   "Print a Postgres connection string for a branch",
		Long: "Print a Postgres connection string for a branch.\n\n" +
			"When the branch has one database and one role, their defaults are used. " +
			"When there are multiple databases or roles, pass --database-name and/or --role-name explicitly; " +
			"inspect candidates with `databases list` and `roles list`. " +
			"When --compute-id is omitted, the branch's primary database compute is used; to connect through " +
			"a specific compute, pass --compute-id and inspect candidates with `computes list`. " +
			"In non-interactive mode, provide " +
			"--workspace-id; the workspace's default branch is used when --branch-id is omitted. " +
			"The output contains connection credentials; protect it like a secret.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			bid := branchID
			if bid == "" && len(args) == 1 {
				bid = args[0]
			}
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			picked, err := pickWorkspaceForCommand(cmd.Context(), client, g.ProjectID, workspaceID)
			if err != nil {
				return err
			}
			target, err := newResourceResolver(client).Resolve(cmd.Context(), resources.ResolveInput{
				ProjectID:   g.ProjectID,
				WorkspaceID: picked,
				BranchID:    bid,
			}, resources.ResourceRequirement{
				Project:   resources.Optional,
				Workspace: resources.Required,
				Branch:    resources.Optional,
			})
			if err != nil {
				return err
			}
			conn, err := resolveConnection(cmd.Context(), client, target.WorkspaceID, target.BranchID, computeID, database, account)
			if err != nil {
				return err
			}
			if conn.ConnectionURL == "" {
				return fmt.Errorf("gateway returned no connection URL for branch %s", target.BranchID)
			}
			connectionURL, err := psqlConnectionURL(conn)
			if err != nil {
				return err
			}
			if reveal && masked {
				return fmt.Errorf("--reveal cannot be combined with --masked")
			}
			if reveal {
				fmt.Fprintln(cmd.ErrOrStderr(), "Warning: connection string contains a password; protect it like a secret.")
			} else {
				connectionURL = maskConnectionPassword(connectionURL)
			}
			fmt.Fprintln(cmd.OutOrStdout(), connectionURL)
			return nil
		},
	}
	cmd.Flags().StringVar(&workspaceID, "workspace-id", "", "Workspace ID")
	cmd.Flags().StringVar(&branchID, "branch-id", "", "Branch ID (defaults to the workspace's default branch)")
	cmd.Flags().StringVar(&computeID, "compute-id", "", "Compute ID (defaults to the branch's primary database compute)")
	cmd.Flags().StringVar(&database, "database-name", "", "Database name (defaults to the branch default)")
	cmd.Flags().StringVar(&account, "role-name", "", "Role/account name (defaults to the branch default)")
	cmd.Flags().BoolVar(&reveal, "reveal", false, "Print the connection password in plain text (sensitive)")
	cmd.Flags().BoolVar(&masked, "masked", false, "Print the connection string with the password masked (default)")
	ApplyCommandSpec(cmd, CommandSpec{Plane: PlaneData, Mutation: MutationReadOnly, Resources: resources.ResourceRequirement{Project: resources.Optional, Workspace: resources.Required, Branch: resources.Optional, Compute: resources.Optional}})
	return cmd
}

func maskConnectionPassword(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.User == nil {
		return rawURL
	}
	username := u.User.Username()
	if username == "" {
		return rawURL
	}
	u.User = url.UserPassword(username, "***")
	return u.String()
}
