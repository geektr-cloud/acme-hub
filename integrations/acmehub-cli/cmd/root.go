package cmd

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

var version = "dev"

var rootCmd = &cobra.Command{
	Use:     "acmehub-cli",
	Short:   "acme-hub certificate fetch agent",
	Long:    "A consumer CLI for acme-hub: fetch certificate material over the /pki/v1 issue endpoint and hand it to user hooks. Private keys stay in memory only.",
	Version: version,
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.AddCommand(agentCmd)
	rootCmd.AddCommand(sockCmd)
	rootCmd.AddCommand(debugCmd)
}

func initConfig() {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("/etc/acmehub-cli")
	viper.AddConfigPath(".")
	viper.SetEnvPrefix("ACMEHUB")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			fmt.Fprintln(os.Stderr, "Error reading config:", err)
		}
	}
}

// Config holds the resolved runtime configuration.
type Config struct {
	Endpoint string
	Token    string
	Proxy    *url.URL
	Domains  []string
	PostExec string
	PostRun  string
	// Client is the reusable SDK client shared by every fetch in this process.
	// Endpoint and token are still passed per Issue call.
	Client *acmehub.Client
}

// loadConfig reads dsn or endpoint/token plus domains/post_exec/post_run from
// viper, normalizes them, validates the post_exec/post_run mutual exclusion and
// builds the reusable acme-hub SDK client. ACME_HUB_PROXY and
// ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP are consumer-side configuration; the
// SDK validates their values and their mutual exclusion.
func loadConfig() (*Config, error) {
	endpoint := strings.TrimRight(viper.GetString("endpoint"), "/")
	token := viper.GetString("token")
	dsn := viper.GetString("dsn")
	domains := splitDomains(viper.GetString("domains"))
	postExec := viper.GetString("post_exec")
	postRun := viper.GetString("post_run")

	if dsn != "" {
		if endpoint != "" || token != "" {
			return nil, fmt.Errorf("dsn cannot be combined with endpoint or token; set dsn alone or use endpoint and token")
		}
		credentials, err := acmehub.ParseDSN(dsn)
		if err != nil {
			return nil, fmt.Errorf("parse dsn: %w", err)
		}
		endpoint = credentials.Endpoint
		token = credentials.Token
	}

	if postExec != "" && postRun != "" {
		return nil, fmt.Errorf("post_exec and post_run are mutually exclusive; set only one")
	}

	proxy, err := parseProxy(os.Getenv("ACME_HUB_PROXY"))
	if err != nil {
		return nil, err
	}

	allowInsecure, err := parseEnvBool("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", os.Getenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP"))
	if err != nil {
		return nil, err
	}

	client, err := acmehub.New(acmehub.Config{
		Timeout:                   acmehub.DefaultTimeout,
		Proxy:                     proxy,
		AllowInsecureLoopbackHTTP: allowInsecure,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize acme-hub client: %w", err)
	}

	return &Config{
		Endpoint: endpoint,
		Token:    token,
		Proxy:    proxy,
		Domains:  domains,
		PostExec: postExec,
		PostRun:  postRun,
		Client:   client,
	}, nil
}

// parseProxy parses ACME_HUB_PROXY into a dedicated proxy URL. An empty value
// disables the proxy. Scheme and host support are validated by the SDK.
func parseProxy(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse ACME_HUB_PROXY: %w", err)
	}
	return u, nil
}

// parseEnvBool parses a boolean environment variable. An empty value is false;
// any value that is not a valid boolean is an error so a typo can never
// silently disable a security-relevant exception.
func parseEnvBool(name, raw string) (bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s: parse %q as boolean: %w", name, raw, err)
	}
	return v, nil
}

// splitDomains splits a comma-separated domain list, trimming whitespace and
// dropping empty entries.
func splitDomains(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func Execute() error {
	return rootCmd.Execute()
}
