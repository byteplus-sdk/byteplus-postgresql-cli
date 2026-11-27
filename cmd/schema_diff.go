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

func newSchemaDiffCmd(ctx ProviderContext) *cobra.Command {
	var workspaceID string
	cmd := &cobra.Command{
		Use:     "schema-diff",
		Short:   "Manage PostgreSQL schema diff jobs",
		Long:    "Create and inspect PostgreSQL schema diff jobs.",
		Example: "byteplus-postgresql-cli schema-diff status --workspace-id ws-xxx --job-id job-xxx",
	}

	status := newSchemaDiffStatusCmd(&workspaceID)
	result := newSchemaDiffResultCmd(&workspaceID)
	download := newSchemaDiffDownloadCmd(&workspaceID)
	for _, child := range []*cobra.Command{status, result, download} {
		child.Flags().StringVar(&workspaceID, "workspace-id", "", "Workspace ID")
		ApplyCommandSpec(child, CommandSpec{
			Plane:    PlaneControl,
			Mutation: MutationReadOnly,
			Resources: resources.ResourceRequirement{
				Project:   resources.Optional,
				Workspace: resources.Required,
			},
		})
		cmd.AddCommand(child)
	}
	return cmd
}

func schemaDiffTarget(cmd *cobra.Command, workspaceID string) (*byteplus.Client, string, error) {
	g := fromCtx(cmd)
	client, err := g.NewVolcClient(cmd.Context())
	if err != nil {
		return nil, "", err
	}
	picked, err := pickWorkspaceForCommand(cmd.Context(), client, g.ProjectID, workspaceID)
	if err != nil {
		return nil, "", err
	}
	return client, picked, nil
}

func schemaDiffJobID(cmd *cobra.Command) (string, error) {
	jobID, err := cmd.Flags().GetString("job-id")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(jobID) == "" {
		return "", fmt.Errorf("--job-id is required")
	}
	return jobID, nil
}

func newSchemaDiffStatusCmd(workspaceID *string) *cobra.Command {
	var jobID string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show schema diff job status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := schemaDiffTarget(cmd, *workspaceID)
			if err != nil {
				return err
			}
			result, err := client.DescribeSchemaDiffJobStatus(cmd.Context(), target, jobID)
			if err != nil {
				return err
			}
			return fromCtx(cmd).Writer().WriteItem(result, nil)
		},
	}
	cmd.Flags().StringVar(&jobID, "job-id", "", "Schema diff job ID (required)")
	return cmd
}

func newSchemaDiffResultCmd(workspaceID *string) *cobra.Command {
	var jobID string
	cmd := &cobra.Command{
		Use:   "result",
		Short: "Show schema diff migration SQL",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := schemaDiffTarget(cmd, *workspaceID)
			if err != nil {
				return err
			}
			result, err := client.DescribeSchemaDiffResultSQLAll(cmd.Context(), target, jobID)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), result)
			return nil
		},
	}
	cmd.Flags().StringVar(&jobID, "job-id", "", "Schema diff job ID (required)")
	return cmd
}

func newSchemaDiffDownloadCmd(workspaceID *string) *cobra.Command {
	var jobID string
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Get schema diff result download URL",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := schemaDiffTarget(cmd, *workspaceID)
			if err != nil {
				return err
			}
			link, err := client.GetSchemaDiffDownloadLink(cmd.Context(), target, jobID)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), link)
			return nil
		},
	}
	cmd.Flags().StringVar(&jobID, "job-id", "", "Schema diff job ID (required)")
	return cmd
}
