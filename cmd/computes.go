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

var computeFields = []string{
	"ComputeName", "ComputeId", "BranchId", "ComputeStatus", "ComputeRole",
	"ServiceType", "AutoScalingLimitMinCU", "AutoScalingLimitMaxCU",
	"EnableAnalytics", "CreateTime", "UpdateTime",
}

func newComputesCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "computes",
		Aliases: []string{"compute"},
		Short:   "Manage PostgreSQL computes",
	}

	// Commands that list or create computes address the branch; commands that
	// take a compute id locate it from the workspace alone.
	branchScoped := CommandSpec{
		Plane: PlaneControl,
		Resources: resources.ResourceRequirement{
			Project:   resources.Optional,
			Workspace: resources.Required,
			Branch:    resources.Optional,
		},
	}
	workspaceScoped := CommandSpec{
		Plane: PlaneControl,
		Resources: resources.ResourceRequirement{
			Project:   resources.Optional,
			Workspace: resources.Required,
		},
	}
	addSpecCommands(cmd, []specCommand{
		{newComputesListCmd(computesScope), branchScoped.withMutation(MutationReadOnly)},
		{newComputesGetCmd(computesWorkspaceScope), workspaceScoped.withMutation(MutationReadOnly)},
		{newComputesCreateCmd(computesScope), branchScoped.withMutation(MutationWriteCapable)},
		{newComputesDeleteCmd(computesWorkspaceScope), workspaceScoped.withMutation(MutationDestructive).withConfirmation()},
		{newComputesRestartCmd(computesScope), branchScoped.withMutation(MutationWriteCapable)},
		{newComputesEnableAPCmd(computesWorkspaceScope), workspaceScoped.withMutation(MutationWriteCapable)},
		{newComputesUpdateCmd(computesWorkspaceScope), workspaceScoped.withMutation(MutationWriteCapable)},
	})
	return cmd
}

type computeScope func(*cobra.Command) (*byteplus.Client, resources.ResourceContext, error)

// computesScope resolves the workspace and branch a compute command addresses;
// the branch defaults to the workspace's default branch.
func computesScope(cmd *cobra.Command) (*byteplus.Client, resources.ResourceContext, error) {
	return resolveComputeTarget(cmd, true)
}

// computesWorkspaceScope addresses the workspace level for commands that take a
// compute id directly.
func computesWorkspaceScope(cmd *cobra.Command) (*byteplus.Client, resources.ResourceContext, error) {
	return resolveComputeTarget(cmd, false)
}

func resolveComputeTarget(cmd *cobra.Command, withBranch bool) (*byteplus.Client, resources.ResourceContext, error) {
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
	input := resources.ResolveInput{ProjectID: g.ProjectID, WorkspaceID: picked}
	requirement := resources.ResourceRequirement{
		Project:   resources.Optional,
		Workspace: resources.Required,
	}
	if withBranch {
		input.BranchID = branchID
		requirement.Branch = resources.Optional
	}
	target, err := newResourceResolver(client).Resolve(cmd.Context(), input, requirement)
	return client, target, err
}

func newComputesListCmd(scope computeScope) *cobra.Command {
	var (
		serviceType string
		paging      listPagination
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List computes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			result, err := client.DescribeComputes(cmd.Context(), target.WorkspaceID, target.BranchID, serviceType)
			if err != nil {
				return err
			}
			items, total, err := paginateLocal(paging, cmd, result.Computes)
			if err != nil {
				return err
			}
			return paging.write(cmd, g, items, computeFields, total, "computes")
		},
	}
	cmd.Flags().StringVar(&serviceType, "service-type", "", "Compute service type")
	paging.bind(cmd, "computes")
	return cmd
}

func newComputesGetCmd(scope computeScope) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get <compute-id>",
		Short: "Get a compute",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			compute, err := client.DescribeComputeDetail(cmd.Context(), target.WorkspaceID, args[0])
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(compute, computeFields)
		},
	}
	return cmd
}

func newComputesCreateCmd(scope computeScope) *cobra.Command {
	var name, role string
	var minCU, maxCU float64
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a compute",
		Long: "Create a compute on a branch.\n\n" +
			"Every branch already owns exactly one Primary compute, so the role you normally create is ReadOnly.\n" +
			"Analytic creates a DuckDB analytics compute; the platform refuses it while the branch's Primary has AP acceleration enabled.\n" +
			"Compute units are optional: when omitted the platform applies its own defaults.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			role = strings.TrimSpace(role)
			if err := validateComputeRole(role); err != nil {
				return err
			}
			if cmd.Flags().Changed("min-cu") || cmd.Flags().Changed("max-cu") {
				if err := validateComputeUnits(minCU, maxCU); err != nil {
					return err
				}
			}
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			compute, err := client.CreateCompute(cmd.Context(), byteplus.CreateComputeParams{
				WorkspaceID: target.WorkspaceID, BranchID: target.BranchID, ComputeName: name, ComputeRole: role,
				AutoScalingLimitMinCU: minCU, AutoScalingLimitMaxCU: maxCU,
			})
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(compute, computeFields)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Compute name")
	cmd.Flags().StringVar(&role, "role", byteplus.ComputeRoleReadOnly, "Compute role: ReadOnly or Analytic (each branch already has one Primary)")
	cmd.Flags().Float64Var(&minCU, "min-cu", 0, "Minimum compute units (0.25-32)")
	cmd.Flags().Float64Var(&maxCU, "max-cu", 0, "Maximum compute units (0.25-32, at most 8x --min-cu)")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

// validateComputeRole rejects an unsupported role locally: the gateway answers a
// bad role with a generic InvalidParameter that names no field.
func validateComputeRole(role string) error {
	switch role {
	case byteplus.ComputeRolePrimary, byteplus.ComputeRoleReadOnly, byteplus.ComputeRoleAnalytic:
		return nil
	default:
		return fmt.Errorf("--role must be %s, %s, or %s, got %q",
			byteplus.ComputeRolePrimary, byteplus.ComputeRoleReadOnly, byteplus.ComputeRoleAnalytic, role)
	}
}

func newComputesDeleteCmd(scope computeScope) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <compute-id>",
		Aliases: []string{"rm"},
		Short:   "Delete a compute",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			if !yes {
				summary := fmt.Sprintf("Delete compute %q? This operation cannot be undone.", args[0])
				if err := confirmDestructiveAction(cmd, args[0], summary, "delete"); err != nil {
					return err
				}
			}
			if err := client.DeleteCompute(cmd.Context(), target.WorkspaceID, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Compute %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

func newComputesRestartCmd(scope computeScope) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "restart <compute-id>",
		Short: "Restart the branch containing a compute",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			if _, err := client.RestartBranch(cmd.Context(), byteplus.RestartBranchParams{
				WorkspaceID: target.WorkspaceID, BranchID: target.BranchID, ComputeIDs: []string{args[0]},
			}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Compute %s restarting\n", args[0])
			return nil
		},
	}
	return cmd
}

func newComputesEnableAPCmd(scope computeScope) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "enable-ap <compute-id>",
		Short: "Enable AP analytics acceleration for a compute",
		Long:  "Enable AP (analytics acceleration) for a compute. This changes the compute's analytics policy; it does not create a separate compute.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			return client.ModifyComputeAnalyticPolicy(cmd.Context(), target.WorkspaceID, args[0])
		},
	}
	return cmd
}

func newComputesUpdateCmd(scope computeScope) *cobra.Command {
	var updateName string
	var updateMin, updateMax float64
	cmd := &cobra.Command{
		Use: "update <compute-id>", Short: "Update compute name or scaling limits",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("name") && !cmd.Flags().Changed("min-cu") && !cmd.Flags().Changed("max-cu") {
				return fmt.Errorf("nothing to update; pass --name, --min-cu, or --max-cu")
			}
			client, target, err := scope(cmd)
			if err != nil {
				return err
			}
			// Rename before resizing. ModifyComputeSpec moves the compute into
			// Modifying, and ModifyComputeName rejects a compute in that state,
			// so the opposite order makes `--name` combined with
			// `--min-cu/--max-cu` fail after the resize has already landed.
			if cmd.Flags().Changed("name") {
				if err := client.ModifyComputeName(cmd.Context(), byteplus.ModifyComputeNameParams{
					WorkspaceID: target.WorkspaceID, ComputeID: args[0], ComputeName: updateName,
				}); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("min-cu") || cmd.Flags().Changed("max-cu") {
				current, err := client.DescribeComputeDetail(cmd.Context(), target.WorkspaceID, args[0])
				if err != nil {
					return err
				}
				if !cmd.Flags().Changed("min-cu") {
					updateMin = current.AutoScalingLimitMinCU
				}
				if !cmd.Flags().Changed("max-cu") {
					updateMax = current.AutoScalingLimitMaxCU
				}
				if _, err := client.ModifyComputeSpec(cmd.Context(), byteplus.ModifyComputeSpecParams{
					WorkspaceID: target.WorkspaceID, ComputeID: args[0], AutoScalingLimitMinCU: updateMin, AutoScalingLimitMaxCU: updateMax,
				}); err != nil {
					return err
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Compute %s updated\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&updateName, "name", "", "New compute name")
	cmd.Flags().Float64Var(&updateMin, "min-cu", 0, "New minimum compute units")
	cmd.Flags().Float64Var(&updateMax, "max-cu", 0, "New maximum compute units")
	return cmd
}
