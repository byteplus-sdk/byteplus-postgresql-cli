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
)

// newLoginCmd authenticates the CLI with BytePlus using the browser Console
// Login (OAuth 2.0 + PKCE) flow, caching temporary STS credentials locally.
func newLoginCmd(ctx ProviderContext) *cobra.Command {
	var (
		profile        string
		region         string
		remote         bool
		endpointURL    string
		skipRegion     bool
		credentialFile string
		assumeYes      bool
	)
	displayName := ctx.DisplayName
	if strings.TrimSpace(displayName) == "" {
		displayName = "the selected cloud provider"
	}
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate with the selected cloud provider in your browser",
		Long: fmt.Sprintf(`Authenticate with %s using OAuth 2.0 + PKCE.
Opens a browser for authentication and caches temporary credentials locally.

Supports three modes:
  - Local (default): opens the browser on this device
  - Remote (--remote): for headless environments, prints a URL and reads the code
  - Credential file (--credential-file): imports an existing login cache

When --region is omitted, the interactive login prompts you to select a
region. The selected region is used as the default for subsequent API calls.
Use --skip-region to authenticate without saving a profile region.`,
			displayName),
		Example: `  byteplus-postgresql-cli login
  byteplus-postgresql-cli login --profile dev --region ap-southeast-1
  byteplus-postgresql-cli login --remote
  byteplus-postgresql-cli login --credential-file /path/to/cache.json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return byteplus.RunConsoleLogin(cmd.Context(), byteplus.ConsoleLoginParams{
				Profile:        profile,
				Region:         region,
				Remote:         remote,
				EndpointURL:    endpointURL,
				SkipRegion:     skipRegion,
				CredentialFile: credentialFile,
				AssumeYes:      assumeYes,
			}, cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	flags := cmd.Flags()
	flags.StringVarP(&profile, "profile", "p", "default", "Credential profile name")
	flags.StringVarP(&region, "region", "r", "", "Cloud region (prompts with a selection list when omitted)")
	flags.BoolVar(&remote, "remote", false, "Enable cross-device remote login mode")
	flags.StringVar(&endpointURL, "endpoint-url", "", "Override the provider signin service endpoint URL")
	flags.BoolVar(&skipRegion, "skip-region", false, "Authenticate without prompting for or saving a default region")
	flags.StringVar(&credentialFile, "credential-file", "", "Import a login cache file into this profile")
	flags.BoolVarP(&assumeYes, "yes", "y", false, "Replace an existing login session without prompting")
	ApplyCommandSpec(cmd, CommandSpec{Plane: PlaneLocal, Mutation: MutationWriteCapable})
	return cmd
}

// newLogoutCmd removes locally cached Console Login credentials and deletes
// console-login profiles. It never touches AK/SK profiles.
func newLogoutCmd(ctx ProviderContext) *cobra.Command {
	var (
		profile string
		all     bool
	)
	provider := ctx.Provider
	displayName := ctx.DisplayName
	if strings.TrimSpace(displayName) == "" {
		displayName = "selected cloud provider"
	}
	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Log out from the selected cloud provider",
		Long: fmt.Sprintf(`Remove locally cached login credentials and delete %s console-login profiles.

This is a purely local operation. It deletes cached credential files from disk
and deletes console-login profiles from the CLI configuration. It does not
delete AK/SK profiles.`,
			displayName),
		Example: `  byteplus-postgresql-cli logout
  byteplus-postgresql-cli logout --profile dev
  byteplus-postgresql-cli logout --all`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return byteplus.RunConsoleLogout(byteplus.ConsoleLogoutParams{
				Provider: provider,
				Profile:  profile,
				All:      all,
			}, cmd.OutOrStdout())
		},
	}
	flags := cmd.Flags()
	flags.StringVarP(&profile, "profile", "p", "default", "Credential profile name")
	flags.BoolVar(&all, "all", false, "Log out all console-login profiles and remove all cached credentials")
	ApplyCommandSpec(cmd, CommandSpec{Plane: PlaneLocal, Mutation: MutationWriteCapable})
	return cmd
}
