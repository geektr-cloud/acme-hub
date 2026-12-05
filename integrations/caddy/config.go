package acmehub

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/caddyserver/caddy/v2"
	sdk "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
	"gopkg.in/yaml.v3"
)

type ProfileConfig struct {
	Endpoint string `yaml:"endpoint"`
	Token    string `yaml:"token"`
	DSN      string `yaml:"dsn"`

	dsnSet bool
}

type yamlProfileConfig struct {
	Endpoint string  `yaml:"endpoint"`
	Token    string  `yaml:"token"`
	DSN      *string `yaml:"dsn"`
}

func (c yamlProfileConfig) profileConfig() ProfileConfig {
	cfg := ProfileConfig{Endpoint: c.Endpoint, Token: c.Token, dsnSet: c.DSN != nil}
	if c.DSN != nil {
		cfg.DSN = *c.DSN
	}
	return cfg
}

type profileNotFound struct {
	profile string
}

func (e *profileNotFound) Error() string {
	return "acmehub: no config found for profile " + e.profile
}

func resolveProfile(profile string) (ProfileConfig, error) {
	if profile == "" || profile == "default" {
		return resolveDefaultProfile()
	}
	return resolveNamedProfile(profile)
}

func resolveDefaultProfile() (ProfileConfig, error) {
	// 1. env no label: CADDY_ACMEHUB_DSN or CADDY_ACMEHUB_ENDPOINT / _TOKEN
	if cfg, found, err := fromEnv(""); err != nil {
		return ProfileConfig{}, err
	} else if found {
		return cfg, nil
	}
	// 2. env with DEFAULT label: CADDY_ACMEHUB_DEFAULT_DSN or _ENDPOINT / _TOKEN
	if cfg, found, err := fromEnv("DEFAULT"); err != nil {
		return ProfileConfig{}, err
	} else if found {
		return cfg, nil
	}
	// 3. yaml top-level bare dsn or endpoint/token
	if cfg, found, err := fromYamlSource(""); err != nil {
		return ProfileConfig{}, err
	} else if found && cfg.ok() {
		return cfg, nil
	}
	// 4. yaml "default" section
	if cfg, found, err := fromYamlSource("default"); err != nil {
		return ProfileConfig{}, err
	} else if found && cfg.ok() {
		return cfg, nil
	}
	return ProfileConfig{}, fmt.Errorf("acmehub: no config found for default profile")
}

func resolveNamedProfile(profile string) (ProfileConfig, error) {
	upper := strings.ToUpper(profile)
	// 1. env CADDY_ACMEHUB_<UPPER>_DSN or _ENDPOINT / _TOKEN
	if cfg, found, err := fromEnv(upper); err != nil {
		return ProfileConfig{}, err
	} else if found {
		return cfg, nil
	}
	// 2. yaml <profile>.dsn or <profile>.endpoint / <profile>.token
	if cfg, found, err := fromYamlSource(profile); err != nil {
		return ProfileConfig{}, err
	} else if found && cfg.ok() {
		return cfg, nil
	}
	return ProfileConfig{}, fmt.Errorf("acmehub: no config found for profile %q", profile)
}

func fromEnv(label string) (ProfileConfig, bool, error) {
	prefix := "CADDY_ACMEHUB_"
	if label != "" {
		prefix = "CADDY_ACMEHUB_" + label + "_"
	}
	dsn, dsnSet := os.LookupEnv(prefix + "DSN")
	cfg := ProfileConfig{
		Endpoint: os.Getenv(prefix + "ENDPOINT"),
		Token:    os.Getenv(prefix + "TOKEN"),
		DSN:      dsn,
		dsnSet:   dsnSet,
	}
	if dsnSet {
		cfg, err := expandProfileConfig(cfg)
		return cfg, true, err
	}
	if !cfg.ok() {
		return ProfileConfig{}, false, nil
	}
	return cfg, true, nil
}

func (c ProfileConfig) ok() bool {
	return c.Endpoint != "" && c.Token != ""
}

// expandProfileConfig turns a DSN into the legacy credential fields used by
// Client.Issue. It never includes the DSN or token in returned errors.
func expandProfileConfig(cfg ProfileConfig) (ProfileConfig, error) {
	if !cfg.dsnSet && cfg.DSN == "" {
		return cfg, nil
	}
	if cfg.Endpoint != "" || cfg.Token != "" {
		return ProfileConfig{}, fmt.Errorf("acmehub: dsn cannot be combined with endpoint or token in the same config source")
	}
	parsed, err := sdk.ParseDSN(cfg.DSN)
	if err != nil {
		return ProfileConfig{}, fmt.Errorf("acmehub: parse DSN: %w", err)
	}
	return ProfileConfig{Endpoint: parsed.Endpoint, Token: parsed.Token}, nil
}

func fromYamlSource(profile string) (ProfileConfig, bool, error) {
	cfg, err := fromYaml(profile)
	if err != nil {
		var notFound *profileNotFound
		if errors.As(err, &notFound) || errors.Is(err, os.ErrNotExist) {
			return ProfileConfig{}, false, nil
		}
		return ProfileConfig{}, true, err
	}
	return cfg, true, nil
}

func fromYaml(profile string) (ProfileConfig, error) {
	path := filepath.Join(caddy.AppDataDir(), "acmehub.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return ProfileConfig{}, err
	}

	// Try parsing as map[string]yamlProfileConfig first (nested profiles).
	var profiles map[string]yamlProfileConfig
	if err := yaml.Unmarshal(data, &profiles); err == nil && len(profiles) > 0 {
		if profile == "" {
			return ProfileConfig{}, &profileNotFound{profile: "(top-level)"}
		}
		if cfg, ok := profiles[profile]; ok {
			return expandProfileConfig(cfg.profileConfig())
		}
		return ProfileConfig{}, &profileNotFound{profile: profile}
	}

	// Try parsing as a single config with top-level bare fields. A pointer DSN
	// distinguishes an absent key from an explicitly empty, malformed value.
	var single yamlProfileConfig
	if err := yaml.Unmarshal(data, &single); err == nil {
		cfg := single.profileConfig()
		if single.DSN != nil || cfg.ok() {
			if profile == "" || profile == "default" {
				return expandProfileConfig(cfg)
			}
			return ProfileConfig{}, &profileNotFound{profile: profile}
		}
	}

	// YAML library errors can quote scalar values, including DSNs and tokens.
	return ProfileConfig{}, fmt.Errorf("acmehub: failed to parse acmehub.yaml")
}
