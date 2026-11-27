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
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
)

// newConfigureCmd manages BytePlus AK/SK credential profiles stored in
// ~/.byteplus/config.json (shared with the official byteplus-postgresql-cli CLI). It
// uses BytePlus access
// is authenticated with a static Access Key / Secret Key pair.
func newConfigureCmd(ctx ProviderContext) *cobra.Command {
	provider := ctx.Provider
	providerDescription := ctx.DisplayName
	credentialDescription := "cloud provider"
	if ctx.ProviderKnown && strings.TrimSpace(providerDescription) != "" {
		credentialDescription = providerDescription
	}
	cmd := &cobra.Command{
		Use:   "configure",
		Short: "Manage cloud provider AK/SK credentials",
		Long: fmt.Sprintf(`Manage credential profiles stored in the selected provider configuration directory.

Access uses a static Access Key / Secret Key pair. Configure a
profile once with `+"`configure set`"+`, or supply credentials per invocation via the
`+byteplus.AccessKeyEnvironment(provider)+` and `+byteplus.SecretKeyEnvironment(provider)+` environment variables for the %s.`,
			credentialDescription),
	}
	set := newConfigureSetCmd(provider)
	get := newConfigureGetCmd(provider)
	list := newConfigureListCmd(provider)
	profile := newConfigureProfileCmd(provider)
	region := newConfigureRegionCmd(provider)
	del := newConfigureDeleteCmd(provider)
	ApplyCommandSpec(set, CommandSpec{Plane: PlaneLocal, Mutation: MutationWriteCapable})
	ApplyCommandSpec(get, CommandSpec{Plane: PlaneLocal, Mutation: MutationReadOnly})
	ApplyCommandSpec(list, CommandSpec{Plane: PlaneLocal, Mutation: MutationReadOnly})
	ApplyCommandSpec(profile, CommandSpec{Plane: PlaneLocal, Mutation: MutationWriteCapable})
	ApplyCommandSpec(region, CommandSpec{Plane: PlaneLocal, Mutation: MutationWriteCapable})
	ApplyCommandSpec(del, CommandSpec{Plane: PlaneLocal, Mutation: MutationDestructive, RequiresConfirmation: true})
	cmd.AddCommand(set, get, list, profile, region, del)
	return cmd
}

func newConfigureSetCmd(providers ...byteplus.Provider) *cobra.Command {
	var (
		profileName  string
		accessKey    string
		secretKey    string
		sessionToken string
		region       string
		endpoint     string
		iamEndpoint  string
		vpcEndpoint  string
		stsEndpoint  string
	)
	provider := providerForCommandTree()
	if len(providers) > 0 {
		provider = providers[0]
	}
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Set a BytePlus AK/SK profile",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(accessKey) == "" {
				return fmt.Errorf("--access-key is required")
			}
			if strings.TrimSpace(secretKey) == "" {
				return fmt.Errorf("--secret-key is required")
			}
			if region == "" {
				spec, _ := byteplus.ProviderSpecFor(provider)
				region = spec.DefaultRegion
			}
			if strings.TrimSpace(endpoint) == "" {
				if err := byteplus.ValidateRegion(region); err != nil {
					return err
				}
			}
			cfg, err := byteplus.LoadFileConfigFor(provider)
			if err != nil {
				return err
			}
			if cfg.Profiles == nil {
				cfg.Profiles = map[string]*byteplus.Profile{}
			}
			name := profileName
			if name == "" {
				name = cfg.Current
			}
			if name == "" {
				name = "default"
			}
			cfg.Profiles[name] = &byteplus.Profile{
				Name:         name,
				Mode:         byteplus.ModeAK,
				Provider:     provider,
				AccessKey:    strings.TrimSpace(accessKey),
				SecretKey:    strings.TrimSpace(secretKey),
				SessionToken: strings.TrimSpace(sessionToken),
				Region:       strings.TrimSpace(region),
				Endpoint:     strings.TrimSpace(endpoint),
				IAMEndpoint:  strings.TrimSpace(iamEndpoint),
				VPCEndpoint:  strings.TrimSpace(vpcEndpoint),
				STSEndpoint:  strings.TrimSpace(stsEndpoint),
			}
			cfg.Current = name
			if err := byteplus.SaveFileConfigFor(provider, cfg); err != nil {
				return err
			}
			path, err := byteplus.ConfigFilePath(provider)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Saved %s profile %q to %s.\n", provider, name, path)
			return nil
		},
	}
	cmd.Flags().StringVar(&profileName, "profile", "", "Profile name (defaults to the current profile or \"default\")")
	cmd.Flags().StringVar(&accessKey, "access-key", "", "Cloud provider Access Key ID")
	cmd.Flags().StringVar(&secretKey, "secret-key", "", "Cloud provider Secret Access Key")
	cmd.Flags().StringVar(&sessionToken, "session-token", "", "STS session token (optional)")
	cmd.Flags().StringVar(&region, "region", "", "Cloud provider region")
	cmd.Flags().StringVar(&endpoint, "endpoint", "", "Custom AIDAP endpoint (optional)")
	cmd.Flags().StringVar(&iamEndpoint, "iam-endpoint", "", "Custom IAM endpoint (optional)")
	cmd.Flags().StringVar(&vpcEndpoint, "vpc-endpoint", "", "Custom VPC endpoint (optional)")
	cmd.Flags().StringVar(&stsEndpoint, "sts-endpoint", "", "Custom STS endpoint (optional)")
	for _, name := range []string{"region", "endpoint", "iam-endpoint", "vpc-endpoint", "sts-endpoint"} {
		if err := cmd.Flags().MarkHidden(name); err != nil {
			panic(err)
		}
	}
	return cmd
}

func newConfigureGetCmd(providers ...byteplus.Provider) *cobra.Command {
	var profileName string
	provider := providerForCommandTree()
	if len(providers) > 0 {
		provider = providers[0]
	}
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Show a BytePlus profile (secret masked)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := byteplus.LoadFileConfigFor(provider)
			if err != nil {
				return err
			}
			name := profileName
			if name == "" {
				name = cfg.Current
			}
			if name == "" {
				name = "default"
			}
			profile, ok := cfg.Profiles[name]
			if !ok {
				return fmt.Errorf("BytePlus profile %q not found; run `byteplus-postgresql-cli configure set --access-key <key> --secret-key <secret>`", name)
			}
			g := fromCtx(cmd)
			item, fields := configureProfileFields(profile, name == cfg.Current)
			return g.Writer().WriteItem(item, fields)
		},
	}
	cmd.Flags().StringVar(&profileName, "profile", "", "Profile name (defaults to the current profile)")
	return cmd
}

func newConfigureListCmd(providers ...byteplus.Provider) *cobra.Command {
	provider := providerForCommandTree()
	var paging listPagination
	if len(providers) > 0 {
		provider = providers[0]
	}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List BytePlus profiles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := byteplus.LoadFileConfigFor(provider)
			if err != nil {
				return err
			}
			names := make([]string, 0, len(cfg.Profiles))
			for name := range cfg.Profiles {
				names = append(names, name)
			}
			sort.Strings(names)
			items := make([]map[string]string, 0, len(names))
			for _, name := range names {
				item, _ := configureProfileFields(cfg.Profiles[name], name == cfg.Current)
				items = append(items, item)
			}
			items, total, err := paginateLocal(paging, cmd, items)
			if err != nil {
				return err
			}
			g := fromCtx(cmd)
			return paging.write(cmd, g, items, configureProfileFieldNames(), total, "profiles")
		},
	}
	paging.bind(cmd, "profiles")
	return cmd
}

func newConfigureProfileCmd(providers ...byteplus.Provider) *cobra.Command {
	provider := providerForCommandTree()
	if len(providers) > 0 {
		provider = providers[0]
	}
	return &cobra.Command{
		Use:   "profile <name>",
		Short: "Switch the current BytePlus profile",
		Args:  configureRequiredArg("profile", "name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			cfg, err := byteplus.LoadFileConfigFor(provider)
			if err != nil {
				return err
			}
			if cfg.Profiles[name] == nil {
				return fmt.Errorf("%s profile %q not found; run `byteplus-postgresql-cli configure list` to see configured profiles", provider, name)
			}
			cfg.Current = name
			if err := byteplus.SaveFileConfigFor(provider, cfg); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Switched to %s profile %q.\n", provider, name)
			return nil
		},
	}
}

func newConfigureRegionCmd(providers ...byteplus.Provider) *cobra.Command {
	provider := providerForCommandTree()
	if len(providers) > 0 {
		provider = providers[0]
	}
	return &cobra.Command{
		Use:   "region <region>",
		Short: "Update the default region of a BytePlus profile",
		Long: `Update the region stored in a credential profile.

The profile comes from the root --profile flag, or the file's current profile
when the flag is omitted. Use the root --region flag to override the region for
a single invocation without changing the stored profile.`,
		Args: configureRequiredArg("region", "region"),
		RunE: func(cmd *cobra.Command, args []string) error {
			region := strings.TrimSpace(args[0])
			if err := byteplus.ValidateProviderRegion(provider, region); err != nil {
				return err
			}
			cfg, err := byteplus.LoadFileConfigFor(provider)
			if err != nil {
				return err
			}
			name := configureProfileName(cfg, fromCtx(cmd).Profile)
			profile := cfg.Profiles[name]
			if profile == nil {
				return fmt.Errorf("%s profile %q not found", provider, name)
			}
			profile.Region = region
			if err := byteplus.SaveFileConfigFor(provider, cfg); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated %s profile %q region to %q.\n", provider, name, region)
			return nil
		},
	}
}

func newConfigureDeleteCmd(providers ...byteplus.Provider) *cobra.Command {
	var yes bool
	provider := providerForCommandTree()
	if len(providers) > 0 {
		provider = providers[0]
	}
	cmd := &cobra.Command{
		Use:     "delete <name>",
		Aliases: []string{"rm"},
		Short:   "Delete a BytePlus profile",
		Long: `Delete one named profile from the BytePlus configuration file.

The profile is named positionally so a delete can never fall through to
whichever profile happens to be current. Deleting the current profile moves
"current" to the first remaining profile, or back to "default" when the file
has none left.`,
		Args: configureRequiredArg("delete", "name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			cfg, err := byteplus.LoadFileConfigFor(provider)
			if err != nil {
				return err
			}
			if cfg.Profiles[name] == nil {
				return fmt.Errorf("%s profile %q not found", provider, name)
			}
			if !yes {
				summary := fmt.Sprintf("Delete %s profile %q from the local configuration file?", provider, name)
				if err := confirmDestructiveAction(cmd, name, summary, "delete"); err != nil {
					return err
				}
			}
			delete(cfg.Profiles, name)
			if cfg.Current == name {
				cfg.Current = "default"
				names := make([]string, 0, len(cfg.Profiles))
				for candidate := range cfg.Profiles {
					names = append(names, candidate)
				}
				sort.Strings(names)
				if len(names) > 0 {
					cfg.Current = names[0]
				}
			}
			if err := byteplus.SaveFileConfigFor(provider, cfg); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Deleted %s profile %q.\n", provider, name)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the confirmation prompt")
	return cmd
}

// configureProfileName resolves the target profile the same way the credential
// resolver does: explicit name, then the file's current profile, then "default".
func configureProfileName(cfg byteplus.FileConfig, explicit string) string {
	if name := strings.TrimSpace(explicit); name != "" {
		return name
	}
	if name := strings.TrimSpace(cfg.Current); name != "" {
		return name
	}
	return "default"
}

func configureRequiredArg(commandName, argumentName string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		usage := fmt.Sprintf("use `%s <%s>`", cmd.CommandPath(), argumentName)
		switch len(args) {
		case 0:
			return fmt.Errorf("%s is required; %s", argumentName, usage)
		case 1:
			if strings.TrimSpace(args[0]) == "" {
				return fmt.Errorf("%s cannot be empty; %s", argumentName, usage)
			}
			return nil
		default:
			return fmt.Errorf("%s accepts exactly one %s; %s", commandName, argumentName, usage)
		}
	}
}

func configureProfileFields(profile *byteplus.Profile, isCurrent bool) (map[string]string, []string) {
	item := map[string]string{
		"profile":    profile.Name,
		"access_key": maskSecret(profile.AccessKey),
		"region":     profile.Region,
		"current":    boolLabel(isCurrent),
	}
	fields := configureProfileFieldNames()
	return item, fields
}

func configureProfileFieldNames() []string {
	return []string{"profile", "current", "access_key", "region"}
}

func maskSecret(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) <= 8 {
		return strings.Repeat("*", len(value))
	}
	return value[:4] + strings.Repeat("*", len(value)-8) + value[len(value)-4:]
}

func boolLabel(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
