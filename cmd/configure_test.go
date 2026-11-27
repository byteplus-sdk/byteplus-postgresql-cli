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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// configureTestHome points $HOME at a temp dir holding one config file so the
// profile commands read and write real state instead of the developer's file.
func configureTestHome(t *testing.T, body string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".byteplus", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runConfigure(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := newRootCmd()
	var out strings.Builder
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"configure"}, args...))
	err := root.Execute()
	return out.String(), err
}

func TestConfigureSetSupportsCustomRegionWithEndpoint(t *testing.T) {
	configureTestHome(t, `{"profiles":{}}`)

	out, err := runConfigure(t,
		"set",
		"--profile", "default",
		"--access-key", "testAK",
		"--secret-key", "testSK",
		"--region", "xx",
		"--endpoint", "https://example.internal",
		"--iam-endpoint", "https://iam.example.internal",
		"--vpc-endpoint", "https://vpc.example.internal",
		"--sts-endpoint", "https://sts.example.internal",
	)
	if err != nil {
		t.Fatalf("configure set with custom endpoint: %v\n%s", err, out)
	}
	cfg, err := byteplus.LoadFileConfig()
	if err != nil {
		t.Fatal(err)
	}
	profile := cfg.Profiles["default"]
	if profile == nil {
		t.Fatal("default profile was not saved")
	}
	if profile.AccessKey != "testAK" {
		t.Fatalf("access key = %q, want testAK", profile.AccessKey)
	}
	if profile.SecretKey != "testSK" {
		t.Fatalf("secret key = %q, want testSK", profile.SecretKey)
	}
	if profile.Region != "xx" {
		t.Fatalf("region = %q, want xx", profile.Region)
	}
	if profile.Endpoint != "https://example.internal" {
		t.Fatalf("endpoint = %q, want https://example.internal", profile.Endpoint)
	}
	if profile.IAMEndpoint != "https://iam.example.internal" {
		t.Fatalf("iam endpoint = %q, want https://iam.example.internal", profile.IAMEndpoint)
	}
	if profile.VPCEndpoint != "https://vpc.example.internal" {
		t.Fatalf("vpc endpoint = %q, want https://vpc.example.internal", profile.VPCEndpoint)
	}
	if profile.STSEndpoint != "https://sts.example.internal" {
		t.Fatalf("sts endpoint = %q, want https://sts.example.internal", profile.STSEndpoint)
	}
	if cfg.Current != "default" {
		t.Fatalf("current = %q, want default", cfg.Current)
	}
}

func TestConfigureSetHidesDevelopmentRoutingFlags(t *testing.T) {
	cmd := newConfigureSetCmd()
	for _, name := range []string{"region", "endpoint", "iam-endpoint", "vpc-endpoint", "sts-endpoint"} {
		flag := cmd.Flags().Lookup(name)
		if flag == nil {
			t.Fatalf("development flag --%s is missing", name)
		}
		if !flag.Hidden {
			t.Fatalf("development flag --%s must be hidden", name)
		}
	}
}

func TestConfigureSetRejectsCustomRegionWithoutEndpoint(t *testing.T) {
	configureTestHome(t, `{"profiles":{}}`)

	_, err := runConfigure(t,
		"set",
		"--access-key", "testAK",
		"--secret-key", "testSK",
		"--region", "xx",
	)
	if err == nil || !strings.Contains(err.Error(), "invalid BytePlus region") {
		t.Fatalf("error = %v, want region validation", err)
	}
}

func TestConfigureProfileSwitchesCurrentProfile(t *testing.T) {
	path := configureTestHome(t, `{"current":"default","profiles":{
		"default":{"name":"default","mode":"ak","access-key":"AKLTAAAAAAAAAAAA","secret-key":"s","region":"ap-southeast-1"},
		"prod":{"name":"prod","mode":"ak","access-key":"AKLTBBBBBBBBBBBB","secret-key":"s","region":"ap-southeast-1"}}}`)

	out, err := runConfigure(t, "profile", "prod")
	if err != nil {
		t.Fatalf("configure profile prod: %v\n%s", err, out)
	}
	cfg, err := byteplus.LoadFileConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Current != "prod" {
		t.Fatalf("current = %q, want prod (file %s)", cfg.Current, path)
	}
	if !strings.Contains(out, `Switched to byteplus profile "prod"`) {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestConfigureProfileRejectsUnknownProfile(t *testing.T) {
	configureTestHome(t, `{"current":"default","profiles":{"default":{"name":"default","mode":"ak","access-key":"AKLTAAAAAAAAAAAA","secret-key":"s"}}}`)

	_, err := runConfigure(t, "profile", "missing")
	if err == nil || !strings.Contains(err.Error(), `profile "missing" not found`) {
		t.Fatalf("error = %v, want not-found rejection", err)
	}
}

func TestConfigureProfileRequiresExactlyOneName(t *testing.T) {
	configureTestHome(t, `{"current":"default","profiles":{}}`)

	for _, args := range [][]string{{"profile"}, {"profile", "a", "b"}, {"profile", "  "}} {
		if _, err := runConfigure(t, args...); err == nil {
			t.Fatalf("configure %v accepted invalid arguments", args)
		}
	}
}

func TestConfigureRegionUpdatesStoredProfile(t *testing.T) {
	configureTestHome(t, `{"current":"prod","profiles":{
		"prod":{"name":"prod","mode":"ak","access-key":"AKLTBBBBBBBBBBBB","secret-key":"s","region":"ap-southeast-1"}}}`)

	out, err := runConfigure(t, "region", "ap-southeast-2")
	if err != nil {
		t.Fatalf("configure region: %v\n%s", err, out)
	}
	cfg, err := byteplus.LoadFileConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Profiles["prod"].Region; got != "ap-southeast-2" {
		t.Fatalf("profile region = %q, want ap-southeast-2", got)
	}
}

func TestConfigureRegionRejectsUnknownRegion(t *testing.T) {
	configureTestHome(t, `{"current":"prod","profiles":{"prod":{"name":"prod","mode":"ak","access-key":"AKLTBBBBBBBBBBBB","secret-key":"s"}}}`)

	_, err := runConfigure(t, "region", "not-a-real-region")
	if err == nil || !strings.Contains(err.Error(), "invalid BytePlus region") {
		t.Fatalf("error = %v, want region validation", err)
	}
}

func TestConfigureDeleteRequiresConfirmation(t *testing.T) {
	path := configureTestHome(t, `{"current":"prod","profiles":{
		"prod":{"name":"prod","mode":"ak","access-key":"AKLTBBBBBBBBBBBB","secret-key":"s","region":"ap-southeast-1"}}}`)

	_, err := runConfigure(t, "delete", "prod")
	if err == nil || !strings.Contains(err.Error(), "without confirmation") {
		t.Fatalf("error = %v, want confirmation refusal", err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("config file must survive a refused delete: %v", statErr)
	}
}

func TestConfigureDeleteRemovesProfileAndMovesCurrent(t *testing.T) {
	configureTestHome(t, `{"current":"prod","profiles":{
		"alpha":{"name":"alpha","mode":"ak","access-key":"AKLTAAAAAAAAAAAA","secret-key":"s"},
		"prod":{"name":"prod","mode":"ak","access-key":"AKLTBBBBBBBBBBBB","secret-key":"s"}}}`)

	out, err := runConfigure(t, "delete", "prod", "--yes")
	if err != nil {
		t.Fatalf("configure delete: %v\n%s", err, out)
	}
	cfg, err := byteplus.LoadFileConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["prod"] != nil {
		t.Fatal("prod profile still present after delete")
	}
	if cfg.Current != "alpha" {
		t.Fatalf("current = %q, want alpha", cfg.Current)
	}
}

func TestConfigureDeleteRequiresPositionalName(t *testing.T) {
	configureTestHome(t, `{"current":"prod","profiles":{"prod":{"name":"prod","mode":"ak","access-key":"AKLTBBBBBBBBBBBB","secret-key":"s"}}}`)

	if _, err := runConfigure(t, "delete", "--yes"); err == nil {
		t.Fatal("configure delete without a name must be rejected, never fall back to the current profile")
	}
}

func TestConfigureDeleteIsDestructiveInCommandSpec(t *testing.T) {
	configure := newConfigureCmd(defaultProviderContext())
	del := commandAtPath(configure, "delete")
	if del == nil {
		t.Fatal("configure delete is not registered")
	}
	if got := del.Annotations[annotationMutation]; got != MutationDestructive {
		t.Fatalf("configure delete mutation = %q, want %q", got, MutationDestructive)
	}
	if got := del.Annotations[annotationRequiresConfirmation]; got != "true" {
		t.Fatalf("configure delete requires_confirmation = %q, want true", got)
	}
}
