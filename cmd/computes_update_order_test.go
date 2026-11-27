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
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// computeUpdateServer records the AIDAP Actions a `computes update` invocation
// sends, and fails ModifyComputeName while the compute is Modifying, which is
// what the real gateway does.
func computeUpdateServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var actions []string
	modifying := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := r.URL.Query().Get("Action")
		mu.Lock()
		actions = append(actions, action)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeComputeDetail", "DescribeCompute":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Compute":{
				"WorkspaceId":"ws-1","ComputeId":"cp-1","ComputeName":"qa","ComputeStatus":"Active",
				"ComputeRole":"ReadOnly","AutoScalingLimitMinCU":0.25,"AutoScalingLimitMaxCU":2}}}`))
		case "ModifyComputeName":
			if modifying {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r","Error":{"Code":"ComputeStatusNotMatch","Message":"The specified compute status not match."}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{}}`))
		case "ModifyComputeSpec":
			modifying = true
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Compute":{
				"WorkspaceId":"ws-1","ComputeId":"cp-1","ComputeName":"qa","ComputeStatus":"Modifying"}}}`))
		default:
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{}}`))
		}
	}))
	t.Cleanup(server.Close)
	return server, &actions
}

// Renaming a compute after resizing it fails: ModifyComputeSpec leaves the
// compute Modifying and ModifyComputeName rejects that state. The command must
// therefore rename first, so a combined call applies both changes.
func TestComputesUpdateRenamesBeforeResizing(t *testing.T) {
	server, actions := computeUpdateServer(t)
	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	root := newRootCmd()
	var out strings.Builder
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(""))
	root.SetArgs([]string{
		"--config-dir", t.TempDir(),
		"computes", "update", "cp-1",
		"--workspace-id", "ws-1",
		"--name", "qa-renamed",
		"--min-cu", "0.5", "--max-cu", "4",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("computes update failed: %v\noutput: %s", err, out.String())
	}
	if !strings.Contains(out.String(), "updated") {
		t.Fatalf("output = %q, want an update confirmation", out.String())
	}

	var order []string
	for _, action := range *actions {
		switch action {
		case "ModifyComputeName", "ModifyComputeSpec":
			order = append(order, action)
		}
	}
	want := []string{"ModifyComputeName", "ModifyComputeSpec"}
	if len(order) != len(want) || order[0] != want[0] || order[1] != want[1] {
		t.Fatalf("action order = %v, want %v", order, want)
	}
}

// Renaming alone must not trigger a resize call.
func TestComputesUpdateNameOnlySkipsResize(t *testing.T) {
	server, actions := computeUpdateServer(t)
	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	root := newRootCmd()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetIn(strings.NewReader(""))
	root.SetArgs([]string{
		"--config-dir", t.TempDir(),
		"computes", "update", "cp-1",
		"--workspace-id", "ws-1",
		"--name", "qa-renamed",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("computes update --name: %v", err)
	}
	for _, action := range *actions {
		if action == "ModifyComputeSpec" {
			t.Fatalf("actions = %v, want no ModifyComputeSpec for a rename-only update", *actions)
		}
	}
}

// The resize path still reads the current spec to fill the unspecified bound.
func TestComputesUpdateResizeKeepsUnspecifiedBound(t *testing.T) {
	var specBody map[string]any
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := r.URL.Query().Get("Action")
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeComputeDetail", "DescribeCompute":
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Compute":{
				"WorkspaceId":"ws-1","ComputeId":"cp-1","ComputeName":"qa","ComputeStatus":"Active",
				"AutoScalingLimitMinCU":0.25,"AutoScalingLimitMaxCU":2}}}`))
		case "ModifyComputeSpec":
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			_ = json.Unmarshal(raw, &specBody)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{"Compute":{"ComputeId":"cp-1"}}}`))
		default:
			_, _ = w.Write([]byte(`{"ResponseMetadata":{"RequestId":"r"},"Result":{}}`))
		}
	}))
	t.Cleanup(server.Close)

	t.Setenv(byteplus.EnvBytePlusAccessKeyID, "test-ak")
	t.Setenv(byteplus.EnvBytePlusSecretAccessKey, "test-sk")
	t.Setenv(byteplus.EnvBytePlusEndpoint, server.URL)
	t.Setenv(byteplus.EnvBytePlusRegion, byteplus.DefaultRegion)

	root := newRootCmd()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetIn(strings.NewReader(""))
	root.SetArgs([]string{
		"--config-dir", t.TempDir(),
		"computes", "update", "cp-1",
		"--workspace-id", "ws-1",
		"--min-cu", "0.5",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("computes update --min-cu: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got := specBody["AutoScalingLimitMinCU"]; got != 0.5 {
		t.Fatalf("AutoScalingLimitMinCU = %v, want 0.5", got)
	}
	if got := specBody["AutoScalingLimitMaxCU"]; got != float64(2) {
		t.Fatalf("AutoScalingLimitMaxCU = %v, want the current 2", got)
	}
}
