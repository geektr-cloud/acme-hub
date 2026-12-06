package acmehub

import (
	"encoding/json"
	"testing"

	"github.com/caddyserver/caddy/v2/caddyconfig"
	_ "github.com/caddyserver/caddy/v2/caddyconfig/httpcaddyfile"
)

func TestRenewalWindowRatioCaddyfile(t *testing.T) {
	tests := []struct {
		name   string
		config string
	}{
		{
			name: "site tls directive",
			config: `{
	admin off
}

*.geektr.co {
	tls {
		get_certificate acmehub
		renewal_window_ratio 0.01
	}
}
`,
		},
		{
			name: "global option",
			config: `{
	admin off
	renewal_window_ratio 0.01
}

*.geektr.co {
	tls {
		get_certificate acmehub
	}
}
`,
		},
	}

	adapter := caddyconfig.GetAdapter("caddyfile")
	if adapter == nil {
		t.Fatal("caddyfile adapter is not registered")
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adapted, _, err := adapter.Adapt([]byte(tt.config), nil)
			if err != nil {
				t.Fatalf("adapt Caddyfile: %v", err)
			}

			var config struct {
				Apps struct {
					TLS struct {
						Automation struct {
							Policies []struct {
								Subjects           []string `json:"subjects"`
								RenewalWindowRatio float64  `json:"renewal_window_ratio"`
							} `json:"policies"`
						} `json:"automation"`
					} `json:"tls"`
				} `json:"apps"`
			}
			if err := json.Unmarshal(adapted, &config); err != nil {
				t.Fatalf("decode adapted config: %v", err)
			}
			policies := config.Apps.TLS.Automation.Policies
			for _, policy := range policies {
				for _, subject := range policy.Subjects {
					if subject != "*.geektr.co" {
						continue
					}
					if policy.RenewalWindowRatio != 0.01 {
						t.Fatalf("renewal_window_ratio = %v, want 0.01", policy.RenewalWindowRatio)
					}
					return
				}
			}
			t.Fatal("no automation policy for *.geektr.co")
		})
	}
}
