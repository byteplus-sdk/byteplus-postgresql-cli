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

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/resources"
)

var (
	vpcFields    = []string{"VpcId", "VpcName", "AccountID", "ProjectName", "CidrBlock", "Status", "IsDefault", "SubnetIDs"}
	subnetFields = []string{"SubnetId", "SubnetName", "VpcID", "AccountID", "ProjectName", "ZoneID", "CidrBlock", "Status", "AvailableIPAddressCount", "IsDefault"}
)

func newWorkspaceNetworkCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "network",
		Short: "Manage workspace network settings",
	}
	vpcs := &cobra.Command{Use: "vpcs", Short: "Manage VPCs"}
	subnets := &cobra.Command{Use: "subnets", Short: "Manage VPC subnets"}
	addSpecCommands(vpcs, []specCommand{
		{newNetworkVPCsListCmd(), CommandSpec{
			Plane:    PlaneControl,
			Mutation: MutationReadOnly,
			Resources: resources.ResourceRequirement{
				Project:   resources.Optional,
				Workspace: resources.Optional,
			},
		}},
	})
	addSpecCommands(subnets, []specCommand{
		{newNetworkSubnetsListCmd(), CommandSpec{
			Plane:    PlaneControl,
			Mutation: MutationReadOnly,
			Resources: resources.ResourceRequirement{
				Project: resources.Optional,
			},
		}},
	})
	addSpecCommands(cmd, []specCommand{
		{newNetworkGetCmd(), CommandSpec{
			Plane:    PlaneControl,
			Mutation: MutationReadOnly,
			Resources: resources.ResourceRequirement{
				Project:   resources.Optional,
				Workspace: resources.Required,
				Branch:    resources.Optional,
			},
		}},
		{newNetworkUpdateCmd(), CommandSpec{
			Plane:    PlaneControl,
			Mutation: MutationWriteCapable,
			Resources: resources.ResourceRequirement{
				Project:   resources.Optional,
				Workspace: resources.Required,
				Branch:    resources.Required,
			},
		}},
	})
	cmd.AddCommand(vpcs, subnets)
	return cmd
}

func newNetworkVPCsListCmd() *cobra.Command {
	var vpcName string
	var vpcOwnerID int64
	var paging listPagination
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List VPCs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			ownerID, err := resolveVPCOwnerID(cmd, client, vpcOwnerID)
			if err != nil {
				return err
			}
			page, err := paging.page(cmd)
			if err != nil {
				return err
			}
			result, err := client.ListVPCs(cmd.Context(), byteplus.ListVPCsParams{
				VPCName:    vpcName,
				VPCOwnerID: ownerID,
				Limit:      page.Limit,
				Offset:     page.Offset,
			})
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.VPCs, vpcFields, result.TotalCount, "VPCs")
		},
	}
	cmd.Flags().StringVar(&vpcName, "vpc-name", "", "Filter by VPC name")
	cmd.Flags().Int64Var(&vpcOwnerID, "vpc-owner-id", 0, "VPC owner account ID (defaults to the caller's account)")
	paging.bind(cmd, "VPCs")
	return cmd
}

func newNetworkSubnetsListCmd() *cobra.Command {
	var vpcID, subnetName string
	var paging listPagination
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List subnets in a VPC",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if vpcID == "" {
				return fmt.Errorf("--vpc-id is required")
			}
			g := fromCtx(cmd)
			client, err := g.NewVolcClient(cmd.Context())
			if err != nil {
				return err
			}
			page, err := paging.page(cmd)
			if err != nil {
				return err
			}
			result, err := client.ListSubnets(cmd.Context(), byteplus.ListSubnetsParams{
				VPCID:      vpcID,
				SubnetName: subnetName,
				Limit:      page.Limit,
				Offset:     page.Offset,
			})
			if err != nil {
				return err
			}
			return paging.write(cmd, g, result.Subnets, subnetFields, result.TotalCount, "subnets")
		},
	}
	cmd.Flags().StringVar(&vpcID, "vpc-id", "", "VPC ID (required)")
	cmd.Flags().StringVar(&subnetName, "subnet-name", "", "Filter by subnet name")
	paging.bind(cmd, "subnets")
	return cmd
}

// resolveVPCOwnerID resolves which account's VPCs to list. An explicit
// --vpc-owner-id wins; otherwise the caller's STS account is used, and a
// --workspace-id provides a fallback when the credentials cannot describe
// themselves.
func resolveVPCOwnerID(cmd *cobra.Command, client *byteplus.Client, explicit int64) (int64, error) {
	if explicit > 0 {
		return explicit, nil
	}
	if accountID, err := client.CallerAccountID(cmd.Context()); err == nil {
		if parsed, parseErr := strconv.ParseInt(accountID, 10, 64); parseErr == nil && parsed > 0 {
			return parsed, nil
		}
	}
	if workspaceID, _ := cmd.Flags().GetString("workspace-id"); workspaceID != "" {
		workspace, err := client.DescribeWorkspaceDetail(cmd.Context(), workspaceID)
		if err != nil {
			return 0, err
		}
		if parsed, parseErr := strconv.ParseInt(workspace.AccountID, 10, 64); parseErr == nil && parsed > 0 {
			return parsed, nil
		}
	}
	return 0, fmt.Errorf("unable to resolve VPC owner account ID from STS identity or workspace; pass --vpc-owner-id explicitly")
}

func newNetworkGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get workspace network settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, target, err := resolveNetworkTarget(cmd, resources.ResourceRequirement{
				Workspace: resources.Required,
			})
			if err != nil {
				return err
			}
			workspace, err := client.DescribeWorkspaceDetail(cmd.Context(), target.WorkspaceID)
			if err != nil {
				return err
			}
			return g.Writer().WriteItem(networkSettings{
				WorkspaceID:      workspace.WorkspaceID,
				BranchID:         target.BranchID,
				VPCID:            workspace.VpcID,
				SubnetID:         workspace.SubnetID,
				InternetProtocol: workspace.InternetProtocol,
			}, nil)
		},
	}
	return cmd
}

func newNetworkUpdateCmd() *cobra.Command {
	var vpcID, subnetID, internetProtocol string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update workspace network settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if vpcID == "" || subnetID == "" || internetProtocol == "" {
				return fmt.Errorf("--vpc-id, --subnet-id, and --internet-protocol are required")
			}
			if err := validateInternetProtocol(internetProtocol); err != nil {
				return err
			}
			client, target, err := resolveNetworkTarget(cmd, resources.ResourceRequirement{
				Workspace: resources.Required,
				Branch:    resources.Required,
			})
			if err != nil {
				return err
			}
			if err := client.ModifyWorkspaceVpcSettings(cmd.Context(), target.WorkspaceID, target.BranchID, vpcID, subnetID, internetProtocol); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Workspace network settings updated")
			return nil
		},
	}
	cmd.Flags().StringVar(&vpcID, "vpc-id", "", "VPC ID (required)")
	cmd.Flags().StringVar(&subnetID, "subnet-id", "", "Subnet ID (required)")
	cmd.Flags().StringVar(&internetProtocol, "internet-protocol", "", "Internet protocol (IPv4 or DualStack, required)")
	return cmd
}

type networkSettings struct {
	WorkspaceID      string `json:"workspace_id" yaml:"workspace_id"`
	BranchID         string `json:"branch_id,omitempty" yaml:"branch_id,omitempty"`
	VPCID            string `json:"vpc_id" yaml:"vpc_id"`
	SubnetID         string `json:"subnet_id" yaml:"subnet_id"`
	InternetProtocol string `json:"internet_protocol" yaml:"internet_protocol"`
}

// resolveNetworkTarget resolves the levels a network command addresses. The
// network API needs a concrete branch, so callers declare whether the branch is
// required; no default is invented here.
func resolveNetworkTarget(cmd *cobra.Command, requirement resources.ResourceRequirement) (*byteplus.Client, resources.ResourceContext, error) {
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
	}, requirement)
	return client, target, err
}
