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
	"os"
	"testing"
)

func TestProviderConfigDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	config := FileConfig{
		Current: "default",
		Profiles: map[string]*Profile{
			"default": {
				Name:      "default",
				Provider:  ProviderBytePlus,
				Mode:      ModeAK,
				AccessKey: "bp-ak",
				SecretKey: "bp-sk",
				Region:    "ap-southeast-1",
			},
		},
	}
	if err := SaveFileConfig(config); err != nil {
		t.Fatal(err)
	}

	path, err := ConfigFilePath(ProviderBytePlus)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("BytePlus config missing: %v", err)
	}
	if got, want := path, home+"/.byteplus/config.json"; got != want {
		t.Fatalf("config path = %q, want %q", got, want)
	}
}

func TestBytePlusProfileWithoutRegionUsesProviderDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{
		EnvAccessKeyID, EnvSecretAccessKey, EnvSessionToken,
		EnvProfile, EnvRegion, EnvLongRegion, EnvLongEndpoint,
		EnvBytePlusAccessKeyID, EnvBytePlusSecretAccessKey, EnvBytePlusSessionToken,
		EnvBytePlusRegion, EnvBytePlusEndpoint, EnvBytePlusIAMEndpoint,
		EnvBytePlusVPCEndpoint, EnvBytePlusSTSEndpoint, EnvBytePlusProfile,
	} {
		t.Setenv(name, "")
	}
	SetRegionOverride("")
	SetProfileOverride("")
	SetProviderOverride("")
	t.Cleanup(func() {
		SetRegionOverride("")
		SetProfileOverride("")
		SetProviderOverride("")
	})

	if err := SaveFileConfigFor(ProviderBytePlus, FileConfig{
		Current: "default",
		Profiles: map[string]*Profile{
			"default": {
				Name:      "default",
				Provider:  ProviderBytePlus,
				Mode:      ModeAK,
				AccessKey: "bp-ak",
				SecretKey: "bp-sk",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	if got := providerForResolution(); got != ProviderBytePlus {
		t.Fatalf("providerForResolution() = %q, want %q", got, ProviderBytePlus)
	}
	resolved, err := ResolveConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Provider != ProviderBytePlus {
		t.Fatalf("resolved provider = %q, want %q", resolved.Provider, ProviderBytePlus)
	}
	if resolved.Region != "ap-southeast-1" {
		t.Fatalf("resolved region = %q, want ap-southeast-1", resolved.Region)
	}
	if resolved.AccessKeyID != "bp-ak" || resolved.SecretAccessKey != "bp-sk" {
		t.Fatalf("resolved credentials = %q/%q, want BytePlus profile credentials", resolved.AccessKeyID, resolved.SecretAccessKey)
	}
}

func TestServiceEndpointEnvironmentOverridesProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(EnvBytePlusIAMEndpoint, "https://iam.env.internal")
	t.Setenv(EnvBytePlusVPCEndpoint, "https://vpc.env.internal")
	t.Setenv(EnvBytePlusSTSEndpoint, "https://sts.env.internal")
	t.Cleanup(func() {
		SetRegionOverride("")
		SetProfileOverride("")
		SetProviderOverride("")
	})

	if err := SaveFileConfig(FileConfig{
		Current: "default",
		Profiles: map[string]*Profile{
			"default": {
				Name:        "default",
				Mode:        ModeAK,
				AccessKey:   "bp-ak",
				SecretKey:   "bp-sk",
				Region:      DefaultRegion,
				IAMEndpoint: "https://iam.profile.internal",
				VPCEndpoint: "https://vpc.profile.internal",
				STSEndpoint: "https://sts.profile.internal",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	resolved, err := ResolveConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if resolved.IAMEndpoint != "https://iam.env.internal" ||
		resolved.VPCEndpoint != "https://vpc.env.internal" ||
		resolved.STSEndpoint != "https://sts.env.internal" {
		t.Fatalf("resolved service endpoints = %q/%q/%q", resolved.IAMEndpoint, resolved.VPCEndpoint, resolved.STSEndpoint)
	}
}
