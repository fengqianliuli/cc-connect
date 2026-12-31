package config

import (
	"os"
	"testing"
)

func TestBridgeOnly(t *testing.T) {
	for _, tc := range []struct {
		name, extra, platform string
		ok                    bool
	}{
		{"default", "only=true", "", false},
		{"loopback", "only=true\nenabled=true\ntoken='test'", "", true},
		{"mixed", "only=true\nenabled=true\ntoken='test'", "[[projects.platforms]]\ntype='mock'", false},
		{"public", "only=true\nenabled=true\ntoken='test'\nlisten='0.0.0.0'", "", false},
		{"unauthenticated", "only=true\nenabled=true", "", false},
		{"insecure", "only=true\nenabled=true\ntoken='test'\ninsecure=true", "", false},
		{"legacy", "enabled=true\ntoken='test'", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + "/config.toml"
			if err := os.WriteFile(path, []byte("[bridge]\n"+tc.extra+"\n[[projects]]\nname='example'\n[projects.agent]\ntype='mock'\n"+tc.platform), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if (err == nil) != tc.ok {
				t.Fatalf("load: %v", err)
			}
			if tc.ok && cfg.Bridge.Listen != "127.0.0.1" {
				t.Fatal("not private")
			}
		})
	}
}
