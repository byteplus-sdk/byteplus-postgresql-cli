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
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/byteplus"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/config"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/log"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/pagination"
	"github.com/byteplus-sdk/byteplus-postgresql-cli/internal/writer"
)

// Version is stamped at build time via -ldflags "-X ...cli.Version=...".
var Version = "dev"

const (
	commandGroupAuthentication = "authentication"
	commandGroupDiscovery      = "discovery"
	commandGroupDatabaseAccess = "database-access"
	commandGroupResources      = "database-resources"
	commandGroupSettings       = "workspace-settings"
	commandGroupTools          = "tools"
)

// Globals holds the resolved global flags for the current invocation. They are
// populated in PersistentPreRunE and read by subcommand handlers via the
// context helper below.
type Globals struct {
	ConfigDir string
	Output    string
	JSON      bool
	Region    string
	Profile   string
	Provider  byteplus.Provider
	Debug     bool
	// ProjectID is the ByteAIDAP project every resource command is scoped to.
	// It is kept separate from the workspace id: the two are different levels
	// of the resource hierarchy and are never interchangeable.
	ProjectID string
}

type ctxKey struct{}

func withGlobals(ctx context.Context, g *Globals) context.Context {
	return context.WithValue(ctx, ctxKey{}, g)
}

func fromCtx(cmd *cobra.Command) *Globals {
	if cmd == nil || cmd.Context() == nil {
		return &Globals{}
	}
	g, _ := cmd.Context().Value(ctxKey{}).(*Globals)
	if g == nil {
		return &Globals{}
	}
	return g
}

func (g *Globals) Writer() *writer.Writer { return writer.New(g.Output) }

// NewVolcClient builds a BytePlus AIDAP control-plane client (workspaces /
// branches) for the PostgreSQL engine from the resolved AK/SK credentials +
// region. Errors are passed through so callers get 错误透传 straight from the
// gateway.
func (g *Globals) NewVolcClient(ctx context.Context) (*byteplus.Client, error) {
	cfg, err := byteplus.ResolveConfig(ctx)
	if err != nil {
		return nil, err
	}
	return byteplus.NewClient(cfg)
}

// Execute wires up the root command and runs the CLI.
func Execute() error {
	byteplus.SetRequestSourceVersion(Version)
	root := NewRootCommand(rootProviderContext())
	executed, err := root.ExecuteC()
	if err == nil {
		ctx := root.Context()
		if executed != nil {
			ctx = executed.Context()
		}
		checkForUpgrade(ctx, executed)
	}
	return err
}

func newRootCmd() *cobra.Command {
	return NewRootCommand(defaultProviderContext())
}

func NewRootCommand(providerContext ProviderContext) *cobra.Command {
	g := &Globals{}
	displayName := "BytePlus"
	longDescription := fmt.Sprintf(`%s PostgreSQL CLI %s — manage %s Serverless Postgres from the terminal.`, displayName, versionLabel(Version), displayName)

	cmd := &cobra.Command{
		Use:           "byteplus-postgresql-cli",
		Short:         fmt.Sprintf("%s PostgreSQL CLI %s", displayName, versionLabel(Version)),
		Long:          longDescription,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
	}
	cmd.SetVersionTemplate("{{.Version}}\n")
	cmd.SetHelpCommandGroupID(commandGroupTools)
	cmd.SetCompletionCommandGroupID(commandGroupTools)

	// Global flags.
	cmd.PersistentFlags().StringVar(&g.ConfigDir, "config-dir", config.DefaultDir(), "Path to config directory")
	_ = cmd.PersistentFlags().MarkHidden("config-dir")
	cmd.PersistentFlags().StringVar(&g.Region, "region", "", fmt.Sprintf("BytePlus region (defaults to $%s or the provider default)", byteplus.EnvRegion))
	cmd.PersistentFlags().StringVar(&g.ProjectID, "project-id", "", "ByteAIDAP project ID the command is scoped to")
	cmd.PersistentFlags().StringVar(&g.Profile, "profile", "", "Credential profile in the BytePlus configuration directory")
	cmd.PersistentFlags().StringVarP(&g.Output, "output", "o", "table", "Set output format (table|json|yaml|csv|tsv)")
	cmd.PersistentFlags().BoolVar(&g.Debug, "debug", false, "Enable debug logging")
	cmd.PersistentFlags().BoolVar(&g.JSON, "json", false, "Output structured results as JSON (shorthand for --output json)")

	cmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if g.JSON {
			g.Output = "json"
		}
		if err := writer.ValidateFormat(g.Output); err != nil {
			return err
		}
		if region := strings.TrimSpace(g.Region); region != "" {
			if err := byteplus.ValidateRegion(region); err != nil {
				return err
			}
		}
		if profile := strings.TrimSpace(g.Profile); profile != "" {
			if err := byteplus.ValidateProfileForProvider(byteplus.ProviderBytePlus, profile); err != nil {
				return err
			}
		}
		if err := validatePaginationFlags(cmd); err != nil {
			return err
		}
		if err := validateRequiredStringFlags(cmd); err != nil {
			return err
		}
		log.SetDebug(g.Debug)
		if err := config.EnsureDir(g.ConfigDir); err != nil {
			return fmt.Errorf("prepare config dir: %w", err)
		}
		// Propagate --region/--profile into the BytePlus credential resolver so
		// every client built this invocation honors them.
		if strings.TrimSpace(g.Region) != "" {
			byteplus.SetRegionOverride(g.Region)
		}
		if strings.TrimSpace(g.Profile) != "" {
			byteplus.SetProfileOverride(g.Profile)
		}
		byteplus.SetProviderOverride(byteplus.ProviderBytePlus)
		g.Provider = byteplus.ProviderBytePlus
		cmd.SetContext(withGlobals(cmd.Context(), g))
		return nil
	}

	tree := NewProviderCommandTree(providerContext)
	for _, group := range tree.Groups {
		cmd.AddGroup(group.Group)
		for _, factory := range group.Factories {
			command := factory(providerContext)
			groupID := group.Group.ID
			addRootCommand(cmd, groupID, command)
		}
	}

	return cmd
}

func addRootCommand(root *cobra.Command, groupID string, commands ...*cobra.Command) {
	for _, command := range commands {
		command.GroupID = groupID
	}
	root.AddCommand(commands...)
}

func validatePaginationFlags(cmd *cobra.Command) error {
	for _, name := range []string{"limit", "offset"} {
		flag := cmd.Flags().Lookup(name)
		if flag == nil {
			continue
		}
		value, err := cmd.Flags().GetInt(name)
		if err != nil {
			return err
		}
		if name == "limit" {
			if _, err := pagination.DefaultPolicy.Normalize(value, 0); err != nil {
				if value < 0 {
					return fmt.Errorf("--limit must be greater than or equal to 0")
				}
				return fmt.Errorf("--limit must be less than or equal to %d, got %d", pagination.DefaultPolicy.MaxLimit, value)
			}
			continue
		}
		if _, err := pagination.DefaultPolicy.Normalize(0, value); err != nil {
			return fmt.Errorf("--offset must be between 0 and %d, got %d", pagination.DefaultPolicy.MaxOffset, value)
		}
	}
	return nil
}

func validateRequiredStringFlags(cmd *cobra.Command) error {
	var validationErr error
	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		if validationErr != nil || flag.Value.Type() != "string" {
			return
		}
		required := false
		if values, ok := flag.Annotations[cobra.BashCompOneRequiredFlag]; ok {
			required = len(values) > 0 && values[0] == "true"
		}
		if required && flag.Changed {
			value, err := cmd.Flags().GetString(flag.Name)
			if err != nil {
				validationErr = err
				return
			}
			if strings.TrimSpace(value) == "" {
				validationErr = fmt.Errorf("--%s is required", flag.Name)
			}
		}
	})
	return validationErr
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func versionLabel(version string) string {
	version = strings.TrimSpace(strings.TrimPrefix(version, "v"))
	if version == "" {
		return "dev"
	}
	return version
}
