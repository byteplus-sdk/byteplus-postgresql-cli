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
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"gopkg.in/yaml.v3"
)

func TestFormatStatusShowsResolvedBytePlusConfiguration(t *testing.T) {
	got := formatStatus(statusSnapshot{Authentication: statusAuthentication{
		Status:         "configured",
		Profile:        "default",
		AccessKey:      "AKLT******7890",
		Region:         "ap-southeast-1",
		CredentialFrom: "profile (~/.byteplus/config.json)",
	}})
	for _, want := range []string{
		"Authentication: configured",
		"Profile: default",
		"Access key: AKLT******7890",
		"Region: ap-southeast-1",
		"Credentials: profile (~/.byteplus/config.json)",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("formatStatus() = %q, want substring %q", got, want)
		}
	}
}

func TestFormatStatusWithoutCredentialsIsActionable(t *testing.T) {
	got := formatStatus(statusSnapshot{Authentication: statusAuthentication{
		Status:         "unauthenticated",
		Region:         byteplus.DefaultRegion,
		CredentialFrom: "none",
	}})
	for _, want := range []string{
		"Authentication: unauthenticated",
		"Region: " + byteplus.DefaultRegion,
		"configure set --access-key <key> --secret-key <secret> --region <region>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("formatStatus() = %q, want substring %q", got, want)
		}
	}
}

func TestBuildStatusSnapshotUsesEnvironmentCredentials(t *testing.T) {
	t.Setenv(byteplus.EnvAccessKeyID, "AKLT1234567890")
	t.Setenv(byteplus.EnvSecretAccessKey, "secret")
	t.Setenv(byteplus.EnvRegion, "cn-shanghai")

	snapshot := buildStatusSnapshot()
	auth := snapshot.Authentication
	if auth.Status != "configured" || auth.Profile != "(env)" ||
		auth.AccessKey != "AKLT******7890" || auth.Region != "cn-shanghai" ||
		auth.CredentialFrom != "environment" {
		t.Fatalf("unexpected environment status: %+v", auth)
	}
}

func TestStatusOmitsConfigurationFields(t *testing.T) {
	cmd := newRootCmd()
	cmd.SetArgs([]string{"status"})
	var output strings.Builder
	cmd.SetOut(&output)

	_ = cmd.Execute()
	got := output.String()
	if strings.Contains(got, "config-dir") || strings.Contains(got, "api-host") {
		t.Fatalf("status output contains hidden configuration fields: %q", got)
	}
}

func TestWriteStructuredStatusJSON(t *testing.T) {
	snapshot := statusSnapshot{
		Authentication: statusAuthentication{
			Status:         "configured",
			Profile:        "production",
			AccessKey:      "AKLT******7890",
			Region:         "ap-southeast-1",
			CredentialFrom: "profile (~/.byteplus/config.json)",
		},
	}
	var output bytes.Buffer
	if err := writeStructuredStatus(&output, "json", snapshot); err != nil {
		t.Fatalf("writeStructuredStatus() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatalf("JSON output is invalid: %v\n%s", err, output.String())
	}
	auth, ok := got["authentication"].(map[string]any)
	if !ok {
		t.Fatalf("authentication = %T, want object", got["authentication"])
	}
	if auth["status"] != "configured" || auth["profile"] != "production" ||
		auth["access_key"] != "AKLT******7890" || auth["region"] != "ap-southeast-1" ||
		auth["credential_from"] != "profile (~/.byteplus/config.json)" {
		t.Fatalf("unexpected JSON status: %s", output.String())
	}
	if _, ok := got["context"]; ok {
		t.Fatalf("status JSON still contains unsupported context: %s", output.String())
	}
}

func TestWriteStructuredStatusYAML(t *testing.T) {
	snapshot := statusSnapshot{
		Authentication: statusAuthentication{
			Status:         "unauthenticated",
			Region:         byteplus.DefaultRegion,
			CredentialFrom: "none",
		},
	}
	var output bytes.Buffer
	if err := writeStructuredStatus(&output, "yaml", snapshot); err != nil {
		t.Fatalf("writeStructuredStatus() error = %v", err)
	}

	var got map[string]any
	if err := yaml.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatalf("YAML output is invalid: %v\n%s", err, output.String())
	}
	auth, ok := got["authentication"].(map[string]any)
	if !ok {
		t.Fatalf("authentication = %T, want object", got["authentication"])
	}
	if auth["status"] != "unauthenticated" || auth["region"] != byteplus.DefaultRegion ||
		auth["credential_from"] != "none" {
		t.Fatalf("unexpected YAML status: %s", output.String())
	}
	if _, ok := got["context"]; ok {
		t.Fatalf("status YAML still contains unsupported context: %s", output.String())
	}
}

func TestBuildStatusSnapshotUsesSelectedProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(byteplus.EnvAccessKeyID, "")
	t.Setenv(byteplus.EnvSecretAccessKey, "")
	t.Setenv(byteplus.EnvRegion, "")
	t.Setenv(byteplus.EnvLongRegion, "")
	t.Setenv(byteplus.EnvProfile, "")

	path := filepath.Join(home, ".byteplus", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data := `{"current":"prod","profiles":{"prod":{"name":"prod","mode":"ak","access-key":"AKLT1234567890","secret-key":"secret","region":"cn-shanghai"}}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	snapshot := buildStatusSnapshot()
	auth := snapshot.Authentication
	if auth.Status != "configured" || auth.Profile != "prod" ||
		auth.AccessKey != "AKLT******7890" || auth.Region != "cn-shanghai" {
		t.Fatalf("unexpected profile status: %+v", auth)
	}
}
