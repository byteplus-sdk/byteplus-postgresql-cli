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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultRegion is the BytePlus region used when none is configured.
	DefaultRegion = "ap-southeast-1"

	// BytePlus credential + routing environment variables. Both the short and
	// long forms are accepted to match the official byteplus-postgresql-cli CLI/SDK.
	EnvAccessKeyID             = "BYTEPLUS_ACCESS_KEY"
	EnvSecretAccessKey         = "BYTEPLUS_SECRET_KEY"
	EnvSessionToken            = "BYTEPLUS_SESSION_TOKEN"
	EnvRegion                  = "BYTEPLUS_REGION"
	EnvEndpoint                = "BYTEPLUS_ENDPOINT"
	EnvIAMEndpoint             = "BYTEPLUS_IAM_ENDPOINT"
	EnvVPCEndpoint             = "BYTEPLUS_VPC_ENDPOINT"
	EnvSTSEndpoint             = "BYTEPLUS_STS_ENDPOINT"
	EnvProfile                 = "BYTEPLUS_PROFILE"
	EnvLongRegion              = "BYTEPLUS_REGION"
	EnvLongEndpoint            = "BYTEPLUS_ENDPOINT"
	EnvBytePlusAccessKeyID     = "BYTEPLUS_ACCESS_KEY"
	EnvBytePlusSecretAccessKey = "BYTEPLUS_SECRET_KEY"
	EnvBytePlusSessionToken    = "BYTEPLUS_SESSION_TOKEN"
	EnvBytePlusRegion          = "BYTEPLUS_REGION"
	EnvBytePlusEndpoint        = "BYTEPLUS_ENDPOINT"
	EnvBytePlusIAMEndpoint     = "BYTEPLUS_IAM_ENDPOINT"
	EnvBytePlusVPCEndpoint     = "BYTEPLUS_VPC_ENDPOINT"
	EnvBytePlusSTSEndpoint     = "BYTEPLUS_STS_ENDPOINT"
	EnvBytePlusProfile         = "BYTEPLUS_PROFILE"

	// ModeAK is a static Access Key / Secret Key profile.
	ModeAK = "ak"
	// ModeConsoleLogin is a browser Console Login profile whose temporary STS
	// credentials are cached under ~/.byteplus/login/cache and refreshed on
	// demand (see console_login.go).
	ModeConsoleLogin = "console-login"
)

// ErrNoCredentials is returned when no credentials could be resolved from env
// or the on-disk profile. The message points the user at browser login (the
// common path) as well as the AK/SK and environment-variable alternatives.
var ErrNoCredentials = fmt.Errorf(
	"missing BytePlus credentials; run `byteplus-postgresql-cli login` to authenticate in your browser, or `byteplus-postgresql-cli configure set --access-key <key> --secret-key <secret> --region <region>`, or set %s and %s",
	EnvAccessKeyID, EnvSecretAccessKey)

var (
	regionOverride   string
	profileOverride  string
	providerOverride Provider
)

// Config is the resolved AK/SK credential + region for a single Client.
type Config struct {
	Provider        Provider
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Region          string
	Endpoint        string
	IAMEndpoint     string
	VPCEndpoint     string
	STSEndpoint     string
	// CallerService is the ServiceCode declared when the Signin OAuth client
	// was registered. Calls made with Signin-issued STS must carry it so the
	// gateway can match the token's openapi scope to the calling service.
	CallerService string
}

// FileConfig is the on-disk profile store (~/.byteplus/config.json), shared
// with the official byteplus-postgresql-cli CLI so profiles configured there are reused.
type FileConfig struct {
	Current  string              `json:"current"`
	Profiles map[string]*Profile `json:"profiles"`
}

// Profile is one named credential set. AK/SK profiles carry AccessKey/SecretKey
// directly; console-login profiles carry only a LoginSession that points at the
// cached STS token bundle (see console_login.go).
type Profile struct {
	Name         string `json:"name"`
	Mode         string `json:"mode"`
	AccessKey    string `json:"access-key"`
	SecretKey    string `json:"secret-key"`
	Region       string `json:"region"`
	Endpoint     string `json:"endpoint"`
	IAMEndpoint  string `json:"iam-endpoint,omitempty"`
	VPCEndpoint  string `json:"vpc-endpoint,omitempty"`
	STSEndpoint  string `json:"sts-endpoint,omitempty"`
	SessionToken string `json:"session-token"`
	// LoginSession identifies the cached Console Login STS token for
	// console-login profiles. It is empty for AK/SK profiles.
	LoginSession string   `json:"login-session,omitempty"`
	Provider     Provider `json:"provider,omitempty"`
}

// ResolveConfig builds a Config for API calls. Credentials come from env vars
// first, then the selected profile in ~/.byteplus/config.json. The region
// comes from --region/env/profile (in that order), defaulting to DefaultRegion.
//
// The ctx argument is accepted for symmetry with the previous site-based
// resolver and future credential providers; it is currently unused.
func ResolveConfig(ctx context.Context) (Config, error) {
	_ = ctx
	provider := providerForResolution()
	spec, err := ProviderSpecFor(provider)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Provider:        provider,
		AccessKeyID:     strings.TrimSpace(os.Getenv(accessKeyEnv(provider))),
		SecretAccessKey: strings.TrimSpace(os.Getenv(secretKeyEnv(provider))),
		SessionToken:    strings.TrimSpace(os.Getenv(sessionTokenEnv(provider))),
		Region:          regionSettingFor(provider),
		Endpoint:        firstEnv(endpointEnv(provider)...),
		IAMEndpoint:     strings.TrimSpace(os.Getenv(EnvBytePlusIAMEndpoint)),
		VPCEndpoint:     strings.TrimSpace(os.Getenv(EnvBytePlusVPCEndpoint)),
		STSEndpoint:     strings.TrimSpace(os.Getenv(EnvBytePlusSTSEndpoint)),
	}

	// Env AK/SK win outright when either is set.
	if cfg.AccessKeyID != "" || cfg.SecretAccessKey != "" {
		if cfg.AccessKeyID == "" {
			return Config{}, fmt.Errorf("missing %s environment variable", EnvAccessKeyID)
		}
		if cfg.SecretAccessKey == "" {
			return Config{}, fmt.Errorf("missing %s environment variable", EnvSecretAccessKey)
		}
	} else {
		fileCfg, profileName, profile, err := LoadSelectedProfileFor(provider)
		if err != nil {
			return Config{}, err
		}
		if profile == nil {
			return Config{}, ErrNoCredentials
		}
		switch strings.ToLower(strings.TrimSpace(profile.Mode)) {
		case "", ModeAK:
			cfg.AccessKeyID = strings.TrimSpace(profile.AccessKey)
			cfg.SecretAccessKey = strings.TrimSpace(profile.SecretKey)
			cfg.SessionToken = strings.TrimSpace(profile.SessionToken)
		case ModeConsoleLogin:
			// Browser Console Login profiles hold no static AK/SK; resolve (and
			// transparently refresh) the cached temporary STS credentials.
			creds, err := EnsureValidLoginToken(provider, fileCfg, profileName)
			if err != nil {
				return Config{}, err
			}
			cfg.AccessKeyID = creds.AccessKeyID
			cfg.SecretAccessKey = creds.SecretAccessKey
			cfg.SessionToken = creds.SessionToken
		default:
			return Config{}, fmt.Errorf("unsupported BytePlus profile mode %q; only AK/SK and console-login profiles are supported", profile.Mode)
		}
		if cfg.Region == "" {
			cfg.Region = strings.TrimSpace(profile.Region)
		}
		if cfg.Endpoint == "" {
			cfg.Endpoint = strings.TrimSpace(profile.Endpoint)
		}
		if cfg.IAMEndpoint == "" {
			cfg.IAMEndpoint = strings.TrimSpace(profile.IAMEndpoint)
		}
		if cfg.VPCEndpoint == "" {
			cfg.VPCEndpoint = strings.TrimSpace(profile.VPCEndpoint)
		}
		if cfg.STSEndpoint == "" {
			cfg.STSEndpoint = strings.TrimSpace(profile.STSEndpoint)
		}
		if cfg.Provider == "" {
			cfg.Provider = profile.Provider
		}
		if cfg.AccessKeyID == "" {
			return Config{}, fmt.Errorf("missing access-key in BytePlus profile")
		}
		if cfg.SecretAccessKey == "" {
			return Config{}, fmt.Errorf("missing secret-key in BytePlus profile")
		}
	}

	if cfg.Region == "" {
		cfg.Region = spec.DefaultRegion
	}
	if err := ValidateProviderRegion(provider, cfg.Region); err != nil {
		return Config{}, err
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = spec.AIDAPEndpoint(cfg.Region)
	}
	return cfg, nil
}

// BytePlusConfigFilePath returns the shared profile file path.
func BytePlusConfigFilePath() (string, error) {
	return ConfigFilePath(ProviderBytePlus)
}

func ConfigFilePath(provider Provider) (string, error) {
	spec, err := ProviderSpecFor(provider)
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get $HOME directory: %w", err)
	}
	return filepath.Join(home, spec.ConfigDir, "config.json"), nil
}

// LoadFileConfig reads the profile store, returning an empty config when the
// file does not exist yet.
func LoadFileConfig() (FileConfig, error) {
	return LoadFileConfigFor(ProviderBytePlus)
}

func LoadFileConfigFor(provider Provider) (FileConfig, error) {
	path, err := ConfigFilePath(provider)
	if err != nil {
		return FileConfig{}, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return FileConfig{Current: "default", Profiles: map[string]*Profile{}}, nil
	}
	if err != nil {
		return FileConfig{}, fmt.Errorf("failed to read BytePlus config: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return FileConfig{Current: "default", Profiles: map[string]*Profile{}}, nil
	}
	var cfg FileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return FileConfig{}, fmt.Errorf("failed to parse BytePlus config: %w", err)
	}
	if cfg.Current == "" {
		cfg.Current = "default"
	}
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]*Profile{}
	}
	return cfg, nil
}

// SaveFileConfig atomically writes the profile store with owner-only perms.
func SaveFileConfig(cfg FileConfig) error {
	return SaveFileConfigFor(ProviderBytePlus, cfg)
}

func SaveFileConfigFor(provider Provider, cfg FileConfig) error {
	path, err := ConfigFilePath(provider)
	if err != nil {
		return err
	}
	if cfg.Current == "" {
		cfg.Current = "default"
	}
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]*Profile{}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create BytePlus config directory: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode BytePlus config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temporary BytePlus config: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("failed to write temporary BytePlus config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to close temporary BytePlus config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to save BytePlus config: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("failed to chmod BytePlus config: %w", err)
	}
	return nil
}

// LoadCurrentProfile returns the currently selected profile, or nil if none.
func LoadCurrentProfile() (*Profile, error) {
	_, _, profile, err := LoadSelectedProfile()
	return profile, err
}

func LoadCurrentProfileFor(provider Provider) (*Profile, error) {
	_, _, profile, err := LoadSelectedProfileFor(provider)
	return profile, err
}

// LoadSelectedProfile resolves the effective profile name (override > env >
// file "current" > "default") and returns the matching profile.
func LoadSelectedProfile() (FileConfig, string, *Profile, error) {
	return LoadSelectedProfileFor(ProviderBytePlus)
}

func LoadSelectedProfileFor(provider Provider) (FileConfig, string, *Profile, error) {
	cfg, err := LoadFileConfigFor(provider)
	if err != nil {
		return FileConfig{}, "", nil, err
	}
	profileName := profileOverride
	if profileName == "" {
		profileName = firstEnv(profileEnv(provider)...)
	}
	if profileName == "" {
		profileName = cfg.Current
	}
	if profileName == "" {
		profileName = "default"
	}
	profile, ok := cfg.Profiles[profileName]
	if !ok {
		return cfg, profileName, nil, nil
	}
	return cfg, profileName, profile, nil
}

// ValidateProfileForProvider rejects an explicitly selected profile that
// belongs to a different provider's isolated config store.
func ValidateProfileForProvider(provider Provider, profileName string) error {
	profileName = strings.TrimSpace(profileName)
	if profileName == "" {
		return nil
	}
	if _, err := ProviderSpecFor(provider); err != nil {
		return err
	}
	current, err := LoadFileConfigFor(provider)
	if err != nil {
		return err
	}
	if profile := current.Profiles[profileName]; profile != nil {
		if profile.Provider != "" && profile.Provider != provider {
			return fmt.Errorf("profile %q belongs to %s, but the selected region uses the %s provider", profileName, profile.Provider, provider)
		}
		return nil
	}
	for candidate := range providerSpecs {
		if candidate == provider {
			continue
		}
		cfg, err := LoadFileConfigFor(candidate)
		if err != nil {
			return err
		}
		if profile := cfg.Profiles[profileName]; profile != nil {
			return fmt.Errorf("profile %q belongs to %s, but the selected region uses the %s provider", profileName, candidate, provider)
		}
	}
	return nil
}

// SetRegionOverride records the --region flag value for RegionSetting.
func SetRegionOverride(region string) { regionOverride = strings.TrimSpace(region) }

// SetProfileOverride records the --profile flag value for profile resolution.
func SetProfileOverride(profile string) { profileOverride = strings.TrimSpace(profile) }

func SetProviderOverride(provider Provider) { providerOverride = provider }

// HasRegionOverride reports whether --region was supplied.
func HasRegionOverride() bool { return regionOverride != "" }

// RegionSetting resolves the effective BytePlus region: --region > env > profile.
func RegionSetting() string {
	return regionSettingFor(ProviderBytePlus)
}

func regionSettingFor(provider Provider) string {
	if regionOverride != "" {
		return regionOverride
	}
	if region := firstEnv(regionEnv(provider)...); region != "" {
		return region
	}
	profile, err := LoadCurrentProfileFor(provider)
	if err == nil && profile != nil {
		return strings.TrimSpace(profile.Region)
	}
	return ""
}

// ValidateRegion checks the region resolves for the aidap service.
func ValidateRegion(region string) error {
	return ValidateProviderRegion(ProviderBytePlus, region)
}

func providerForResolution() Provider {
	if providerOverride != "" {
		return providerOverride
	}
	if regionOverride != "" {
		if provider, err := ProviderForRegion(regionOverride); err == nil {
			return provider
		}
	}
	if os.Getenv(EnvBytePlusAccessKeyID) != "" || os.Getenv(EnvBytePlusSecretAccessKey) != "" ||
		os.Getenv(EnvBytePlusProfile) != "" || os.Getenv(EnvBytePlusEndpoint) != "" ||
		os.Getenv(EnvBytePlusIAMEndpoint) != "" || os.Getenv(EnvBytePlusVPCEndpoint) != "" ||
		os.Getenv(EnvBytePlusSTSEndpoint) != "" {
		return ProviderBytePlus
	}
	if region := firstEnv(EnvLongRegion, EnvRegion, EnvBytePlusRegion); region != "" {
		if provider, err := ProviderForRegion(region); err == nil {
			return provider
		}
	}
	if profile, err := LoadCurrentProfileFor(ProviderBytePlus); err == nil && profile != nil {
		return ProviderBytePlus
	}
	return ProviderBytePlus
}

func accessKeyEnv(provider Provider) string {
	if provider == ProviderBytePlus {
		return EnvBytePlusAccessKeyID
	}
	return EnvAccessKeyID
}

func AccessKeyEnvironment(provider Provider) string { return accessKeyEnv(provider) }

func secretKeyEnv(provider Provider) string {
	if provider == ProviderBytePlus {
		return EnvBytePlusSecretAccessKey
	}
	return EnvSecretAccessKey
}

func SecretKeyEnvironment(provider Provider) string { return secretKeyEnv(provider) }

func sessionTokenEnv(provider Provider) string {
	if provider == ProviderBytePlus {
		return EnvBytePlusSessionToken
	}
	return EnvSessionToken
}

func regionEnv(provider Provider) []string {
	if provider == ProviderBytePlus {
		return []string{EnvBytePlusRegion}
	}
	return []string{EnvLongRegion, EnvRegion}
}

func RegionEnvironment(provider Provider) string {
	values := regionEnv(provider)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func endpointEnv(provider Provider) []string {
	if provider == ProviderBytePlus {
		return []string{EnvBytePlusEndpoint}
	}
	return []string{EnvLongEndpoint, EnvEndpoint}
}

func profileEnv(provider Provider) []string {
	if provider == ProviderBytePlus {
		return []string{EnvBytePlusProfile}
	}
	return []string{EnvProfile}
}

func firstEnv(names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value
		}
	}
	return ""
}
