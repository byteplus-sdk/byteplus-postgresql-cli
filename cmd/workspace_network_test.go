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

import "testing"

func TestWorkspaceNetworkExposesReadCommand(t *testing.T) {
	network := newWorkspaceNetworkCmd(defaultProviderContext())
	if _, _, err := network.Find([]string{"get"}); err != nil {
		t.Fatalf("network get is not registered: %v", err)
	}
}

func TestWorkspaceNetworkExposesVPCOrSubnetListing(t *testing.T) {
	network := newWorkspaceNetworkCmd(defaultProviderContext())
	for _, path := range [][]string{{"vpcs", "list"}, {"subnets", "list"}} {
		if _, _, err := network.Find(path); err != nil {
			t.Fatalf("network %v is not registered: %v", path, err)
		}
	}
}

func TestNetworkSubnetsListRequiresVPCID(t *testing.T) {
	cmd := newNetworkSubnetsListCmd()
	if err := cmd.RunE(cmd, nil); err == nil {
		t.Fatal("subnets list must reject a missing --vpc-id before any API call")
	}
}
