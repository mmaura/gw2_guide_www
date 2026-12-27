package main

import (
	"strings"
	"testing"
)

func TestSiteOrigin(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("ACCOUNT_HASH_SECRET", strings.Repeat("s", minHashSecret))
	t.Setenv("SMTP_HOST", "")
	for _, c := range []struct {
		site, allowed, want string
		ok                  bool
	}{
		{"", "", "", true},
		{"https://gw2.example.org", "", "https://gw2.example.org", true},
		{"https://GW2.example.org:443/", "", "https://gw2.example.org", true},
		{"https://gw2.example.org:8443/portal", "", "https://gw2.example.org:8443", true},
		{"http://localhost:4321", "", "http://localhost:4321", true},
		{"https://gw2.example.org", "https://other.example,http://localhost:4321/", "https://other.example http://localhost:4321", true},
		{"http://gw2.example.org", "", "", false},
		{"gw2.example.org", "", "", false},
		{"https://user@gw2.example.org", "", "", false},
		{"https://gw2.example.org?x=1", "", "", false},
	} {
		t.Setenv("SITE_URL", c.site)
		t.Setenv("ALLOWED_ORIGINS", c.allowed)
		config, err := lireConfig()
		if got := strings.Join(config.Origines, " "); (err == nil) != c.ok || got != c.want {
			t.Errorf("SITE_URL %q, ALLOWED_ORIGINS %q: got %q, %v", c.site, c.allowed, got, err)
		}
	}
}
