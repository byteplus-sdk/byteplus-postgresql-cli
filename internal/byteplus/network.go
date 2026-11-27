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

package byteplus

import (
	"context"
	"fmt"

	"github.com/byteplus-sdk/byteplus-go-sdk-v2/service/vpc"
)

// ListVPCsParams filters the VPC listing. AIDAP workspaces live in the caller's
// own account, so VPCOwnerID is normally the STS account of the current
// credentials.
type ListVPCsParams struct {
	VPCName    string
	VPCOwnerID int64
	Limit      int
	Offset     int
}

type VPC struct {
	VpcID       string   `json:"VpcId"`
	VpcName     string   `json:"VpcName"`
	AccountID   string   `json:"AccountId"`
	ProjectName string   `json:"ProjectName"`
	CidrBlock   string   `json:"CidrBlock"`
	Status      string   `json:"Status"`
	IsDefault   bool     `json:"IsDefault"`
	SubnetIDs   []string `json:"SubnetIds"`
}

type ListVPCsResult struct {
	TotalCount int
	VPCs       []VPC
}

func (c *Client) ListVPCs(ctx context.Context, params ListVPCsParams) (ListVPCsResult, error) {
	limit, offset := normalizeListWindow(params.Limit, params.Offset)
	pageSize, pageNumber, skip := vpcPageWindow(limit, offset)
	var result ListVPCsResult
	for len(result.VPCs) < limit {
		req := (&vpc.DescribeVpcsInput{}).SetPageNumber(pageNumber).SetPageSize(pageSize)
		if params.VPCName != "" {
			req.SetVpcName(params.VPCName)
		}
		if params.VPCOwnerID > 0 {
			req.SetVpcOwnerId(params.VPCOwnerID)
		}
		resp, err := c.vpc.DescribeVpcsWithContext(ctx, req)
		if err != nil {
			return ListVPCsResult{}, fmt.Errorf("failed to describe VPCs: %w", err)
		}
		result.TotalCount = int(int64Value(resp.TotalCount))
		for index, item := range resp.Vpcs {
			if index < skip || item == nil {
				continue
			}
			result.VPCs = append(result.VPCs, mapVPC(item))
			if len(result.VPCs) == limit {
				break
			}
		}
		if len(resp.Vpcs) < int(pageSize) || len(result.VPCs) == limit {
			break
		}
		pageNumber++
		skip = 0
	}
	return result, nil
}

func mapVPC(item *vpc.VpcForDescribeVpcsOutput) VPC {
	return VPC{
		VpcID:       stringValue(item.VpcId),
		VpcName:     stringValue(item.VpcName),
		AccountID:   stringValue(item.AccountId),
		ProjectName: stringValue(item.ProjectName),
		CidrBlock:   stringValue(item.CidrBlock),
		Status:      stringValue(item.Status),
		IsDefault:   boolValue(item.IsDefault),
		SubnetIDs:   stringPointersValue(item.SubnetIds),
	}
}

type ListSubnetsParams struct {
	VPCID      string
	SubnetName string
	Limit      int
	Offset     int
}

type Subnet struct {
	SubnetID                string `json:"SubnetId"`
	SubnetName              string `json:"SubnetName"`
	VpcID                   string `json:"VpcId"`
	AccountID               string `json:"AccountId"`
	ProjectName             string `json:"ProjectName"`
	ZoneID                  string `json:"ZoneId"`
	CidrBlock               string `json:"CidrBlock"`
	Status                  string `json:"Status"`
	AvailableIPAddressCount int64  `json:"AvailableIpAddressCount"`
	IsDefault               bool   `json:"IsDefault"`
}

type ListSubnetsResult struct {
	TotalCount int
	Subnets    []Subnet
}

func (c *Client) ListSubnets(ctx context.Context, params ListSubnetsParams) (ListSubnetsResult, error) {
	if err := c.validateVPCExists(ctx, params.VPCID); err != nil {
		return ListSubnetsResult{}, err
	}
	limit, offset := normalizeListWindow(params.Limit, params.Offset)
	pageSize, pageNumber, skip := vpcPageWindow(limit, offset)
	var result ListSubnetsResult
	for len(result.Subnets) < limit {
		req := (&vpc.DescribeSubnetsInput{}).
			SetVpcId(params.VPCID).
			SetPageNumber(pageNumber).
			SetPageSize(pageSize)
		if params.SubnetName != "" {
			req.SetSubnetName(params.SubnetName)
		}
		resp, err := c.vpc.DescribeSubnetsWithContext(ctx, req)
		if err != nil {
			return ListSubnetsResult{}, fmt.Errorf("failed to describe subnets: %w", err)
		}
		result.TotalCount = int(int64Value(resp.TotalCount))
		for index, item := range resp.Subnets {
			if index < skip || item == nil {
				continue
			}
			result.Subnets = append(result.Subnets, mapSubnet(item))
			if len(result.Subnets) == limit {
				break
			}
		}
		if len(resp.Subnets) < int(pageSize) || len(result.Subnets) == limit {
			break
		}
		pageNumber++
		skip = 0
	}
	return result, nil
}

func normalizeListWindow(limit, offset int) (int, int) {
	if limit <= 0 || limit > MaxPageLimit {
		limit = DefaultListLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func vpcPageWindow(limit, offset int) (pageSize, pageNumber int64, skip int) {
	pageSize = int64(MaxPageLimit)
	pageNumber = int64(offset/MaxPageLimit + 1)
	skip = offset % MaxPageLimit
	return pageSize, pageNumber, skip
}

func mapSubnet(item *vpc.SubnetForDescribeSubnetsOutput) Subnet {
	return Subnet{
		SubnetID:                stringValue(item.SubnetId),
		SubnetName:              stringValue(item.SubnetName),
		VpcID:                   stringValue(item.VpcId),
		AccountID:               stringValue(item.AccountId),
		ProjectName:             stringValue(item.ProjectName),
		ZoneID:                  stringValue(item.ZoneId),
		CidrBlock:               stringValue(item.CidrBlock),
		Status:                  stringValue(item.Status),
		AvailableIPAddressCount: int64Value(item.AvailableIpAddressCount),
		IsDefault:               boolValue(item.IsDefault),
	}
}

// validateVPCExists turns an empty subnet list for an unknown VPC into a clear
// local error, since DescribeSubnets otherwise returns an empty page.
func (c *Client) validateVPCExists(ctx context.Context, vpcID string) error {
	resp, err := c.vpc.DescribeVpcsWithContext(ctx, (&vpc.DescribeVpcsInput{}).
		SetVpcIds(stringSlicePointers([]string{vpcID})).
		SetPageNumber(1).
		SetPageSize(1))
	if err != nil {
		return fmt.Errorf("failed to validate VPC %q: %w", vpcID, err)
	}
	if resp == nil || len(resp.Vpcs) == 0 {
		return fmt.Errorf("VPC %q does not exist or is not accessible", vpcID)
	}
	return nil
}
