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

var endpointFields = []string{"EndpointId", "EndpointName", "EndpointType", "Addresses"}

// newEndpointsCmd manages a workspace's endpoints. Endpoint listing resolves
// the branch and the compute an endpoint belongs to.
func newEndpointsCmd(ctx ProviderContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "endpoints",
		Aliases: []string{"endpoint"},
		Short:   "Manage PostgreSQL workspace endpoints on " + ctx.DisplayName,
	}
	addSpecCommands(cmd, []specCommand{
		{newEndpointsListCmd(ctx), CommandSpec{
			Plane:    PlaneControl,
			Mutation: MutationReadOnly,
			Resources: resources.ResourceRequirement{
				Project:   resources.Optional,
				Workspace: resources.Required,
				Branch:    resources.Optional,
				Compute:   resources.Optional,
			},
		}},
	})
	return cmd
}

func newEndpointsListCmd(ctx ProviderContext) *cobra.Command {
	var paging listPagination
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List workspace endpoints",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			g := fromCtx(cmd)
			client, target, err := resolveEndpointsTarget(cmd)
			if err != nil {
				return err
			}
			result, err := client.DescribeWorkspaceEndpoints(cmd.Context(), byteplus.DescribeWorkspaceEndpointsParams{
				WorkspaceID: target.WorkspaceID,
				BranchID:    target.BranchID,
				ComputeID:   target.ComputeID,
			})
			if err != nil {
				return err
			}
			rows := endpointTableRows(result.Endpoints)
			items, total, err := paginateLocal(paging, cmd, rows)
			if err != nil {
				return err
			}
			return paging.write(cmd, g, items, endpointFields, total, "endpoints")
		},
	}
	paging.bind(cmd, "endpoints")
	return cmd
}

// resolveEndpointsTarget resolves the workspace, branch, and compute an endpoint
// listing addresses.
func resolveEndpointsTarget(cmd *cobra.Command) (*byteplus.Client, resources.ResourceContext, error) {
	g := fromCtx(cmd)
	client, err := g.NewVolcClient(cmd.Context())
	if err != nil {
		return nil, resources.ResourceContext{}, err
	}
	workspaceID, _ := cmd.Flags().GetString("workspace-id")
	branchID, _ := cmd.Flags().GetString("branch-id")
	computeID, _ := cmd.Flags().GetString("compute-id")
	picked, err := pickWorkspaceForCommand(cmd.Context(), client, g.ProjectID, workspaceID)
	if err != nil {
		return nil, resources.ResourceContext{}, err
	}
	target, err := newResourceResolver(client).Resolve(cmd.Context(), resources.ResolveInput{
		ProjectID:   g.ProjectID,
		WorkspaceID: picked,
		BranchID:    branchID,
		ComputeID:   computeID,
	}, resources.ResourceRequirement{
		Project:   resources.Optional,
		Workspace: resources.Required,
		Branch:    resources.Optional,
		Compute:   resources.Optional,
	})
	return client, target, err
}

type endpointTableRow struct {
	EndpointID   string
	EndpointName string
	EndpointType string
	Addresses    string
}

func endpointTableRows(endpoints []byteplus.Endpoint) []endpointTableRow {
	rows := make([]endpointTableRow, 0, len(endpoints))
	for _, endpoint := range endpoints {
		addresses := make([]string, 0, len(endpoint.Addresses))
		for _, address := range endpoint.Addresses {
			host := address.AddressDomain
			if host == "" {
				host = address.IPAddress
			}
			port := ""
			if address.AddressPort > 0 {
				port = fmt.Sprintf(":%d", address.AddressPort)
			}
			ip := address.IPAddress
			if ip == "" {
				ip = address.IPv6Address
			}
			detail := fmt.Sprintf("%s %s%s", address.AddressType, host, port)
			if ip != "" && ip != host {
				detail += " (" + ip + ")"
			}
			addresses = append(addresses, strings.TrimSpace(detail))
		}
		rows = append(rows, endpointTableRow{
			EndpointID:   endpoint.EndpointID,
			EndpointName: endpoint.EndpointName,
			EndpointType: endpoint.EndpointType,
			Addresses:    strings.Join(addresses, "\n"),
		})
	}
	return rows
}
