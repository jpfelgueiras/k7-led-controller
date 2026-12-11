package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

func securityConfigValues(t *testing.T, mode string) (map[string]string, string) {
	t.Helper()
	dir := t.TempDir()
	cert := filepath.Join(dir, "controller.crt")
	key := filepath.Join(dir, "controller.key")
	if err := os.WriteFile(cert, []byte("certificate placeholder"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("private key placeholder"), 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"HTTP_HOST":     "192.168.1.10",
		"SECURITY_MODE": mode,
		"TLS_CERT_FILE": cert,
		"TLS_KEY_FILE":  key,
	}, dir
}

func TestSecurityConfigStandaloneDefaultsAndRequiresReadablePrivatePair(t *testing.T) {
	values, _ := securityConfigValues(t, "")
	delete(values, "SECURITY_MODE")
	cfg, err := Parse(lookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SecurityMode != contracts.SecurityStandalone {
		t.Fatalf("default security mode = %q, want standalone", cfg.SecurityMode)
	}
	if cfg.TLSCertFile != values["TLS_CERT_FILE"] || cfg.TLSKeyFile != values["TLS_KEY_FILE"] {
		t.Fatalf("TLS file paths were not retained: %+v", cfg)
	}

	for _, test := range []struct {
		name   string
		change func(map[string]string)
	}{
		{name: "missing cert", change: func(v map[string]string) { delete(v, "TLS_CERT_FILE") }},
		{name: "missing key", change: func(v map[string]string) { delete(v, "TLS_KEY_FILE") }},
		{name: "unreadable cert path", change: func(v map[string]string) { v["TLS_CERT_FILE"] = filepath.Join(t.TempDir(), "missing.crt") }},
		{name: "unreadable key path", change: func(v map[string]string) { v["TLS_KEY_FILE"] = filepath.Join(t.TempDir(), "missing.key") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			invalid, _ := securityConfigValues(t, "standalone")
			test.change(invalid)
			if _, err := Parse(lookup(invalid)); err == nil {
				t.Fatal("Parse() accepted invalid TLS file configuration")
			}
		})
	}
}

func TestSecurityConfigRequiresPrivateTLSKeyPermissions(t *testing.T) {
	values, _ := securityConfigValues(t, "standalone")
	if err := os.Chmod(values["TLS_KEY_FILE"], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(lookup(values)); err == nil || !strings.Contains(err.Error(), "TLS_KEY_FILE") {
		t.Fatalf("Parse() error = %v, want private-key permissions error", err)
	}
}

func TestSecurityConfigTrustedProxyRequiresSpecificValidCIDRs(t *testing.T) {
	base := map[string]string{"HTTP_HOST": "127.0.0.1", "SECURITY_MODE": "trusted-proxy"}
	for _, test := range []struct {
		name  string
		value string
		want  []string
	}{
		{name: "single", value: "192.168.1.20/32", want: []string{"192.168.1.20/32"}},
		{name: "masked", value: "10.20.30.12/24", want: []string{"10.20.30.0/24"}},
		{name: "multiple", value: "127.0.0.1/32, 192.168.1.0/24", want: []string{"127.0.0.1/32", "192.168.1.0/24"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			values := cloneConfigValues(base)
			values["TRUSTED_PROXY_CIDRS"] = test.value
			cfg, err := Parse(lookup(values))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cfg.TrustedProxyCIDRs, test.want) {
				t.Fatalf("trusted proxy CIDRs = %#v, want %#v", cfg.TrustedProxyCIDRs, test.want)
			}
		})
	}
	for _, invalid := range []string{"", " ", "not-a-cidr", "127.0.0.1", "127.0.0.1/32,", "::/0", "0.0.0.0/0", "224.0.0.0/4", "::ffff:192.168.1.1/128"} {
		t.Run("reject "+invalid, func(t *testing.T) {
			values := cloneConfigValues(base)
			values["TRUSTED_PROXY_CIDRS"] = invalid
			if _, err := Parse(lookup(values)); err == nil {
				t.Fatalf("Parse() accepted trusted proxy CIDR %q", invalid)
			}
		})
	}
	lan := cloneConfigValues(base)
	lan["HTTP_HOST"] = "192.168.1.10"
	lan["TRUSTED_PROXY_CIDRS"] = "192.168.1.10/32,10.20.30.5/32"
	if _, err := Parse(lookup(lan)); err != nil {
		t.Fatalf("trusted-proxy LAN bind should be valid when its health peer is explicitly allowed: %v", err)
	}
	lan["TRUSTED_PROXY_CIDRS"] = "10.20.30.5/32"
	if _, err := Parse(lookup(lan)); err == nil {
		t.Fatal("trusted-proxy LAN bind must explicitly include HTTP_HOST for the local healthcheck")
	}
}

func TestSecurityConfigInsecureDevelopmentRequiresLoopbackAndNoTLS(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1"} {
		t.Run("loopback "+host, func(t *testing.T) {
			values := map[string]string{"HTTP_HOST": host, "SECURITY_MODE": "insecure-development"}
			cfg, err := Parse(lookup(values))
			if err != nil || cfg.SecurityMode != contracts.SecurityInsecureDevelopment {
				t.Fatalf("Parse() = %+v, %v", cfg, err)
			}
		})
	}
	for _, host := range []string{"192.168.1.10", "0.0.0.0"} {
		values := map[string]string{"HTTP_HOST": host, "SECURITY_MODE": "insecure-development"}
		if _, err := Parse(lookup(values)); err == nil {
			t.Fatalf("Parse() accepted insecure-development bind %q", host)
		}
	}
	values, _ := securityConfigValues(t, "insecure-development")
	values["HTTP_HOST"] = "127.0.0.1"
	if _, err := Parse(lookup(values)); err == nil {
		t.Fatal("Parse() accepted TLS settings in insecure-development mode")
	}
}

func TestSecurityConfigAdminPasswordIsOnlyAFilePathAndMustBeAbsolute(t *testing.T) {
	values, _ := securityConfigValues(t, "standalone")
	secretPath := filepath.Join(t.TempDir(), "bootstrap-password")
	secret := "never-add-this-value-to-config"
	values["ADMIN_PASSWORD_FILE"] = secretPath
	cfg, err := Parse(lookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdminPasswordFile != secretPath || strings.Contains(fmt.Sprintf("%+v", cfg), secret) {
		t.Fatalf("config retained bootstrap secret content: %+v", cfg)
	}
	values["ADMIN_PASSWORD_FILE"] = "relative-password-file"
	if _, err := Parse(lookup(values)); err == nil {
		t.Fatal("Parse() accepted a relative ADMIN_PASSWORD_FILE")
	}
}

func TestSecurityConfigDoesNotRequireTLSOrInspectProxyCIDRsOutsideTheirMode(t *testing.T) {
	values := map[string]string{"HTTP_HOST": "127.0.0.1", "SECURITY_MODE": "trusted-proxy", "TRUSTED_PROXY_CIDRS": "127.0.0.1/32"}
	cfg, err := Parse(lookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLSCertFile != "" || cfg.TLSKeyFile != "" {
		t.Fatalf("trusted-proxy mode retained unexpected TLS paths: %+v", cfg)
	}
	values = map[string]string{"HTTP_HOST": "127.0.0.1", "SECURITY_MODE": "insecure-development", "TRUSTED_PROXY_CIDRS": "malformed"}
	if _, err := Parse(lookup(values)); err != nil {
		t.Fatalf("proxy CIDRs should be ignored outside trusted-proxy mode: %v", err)
	}
	values = map[string]string{"HTTP_HOST": "192.168.1.10", "SECURITY_MODE": "invalid"}
	if _, err := Parse(lookup(values)); err == nil {
		t.Fatal("Parse() accepted an unknown SECURITY_MODE")
	}
}

func cloneConfigValues(values map[string]string) map[string]string {
	copy := make(map[string]string, len(values))
	for key, value := range values {
		copy[key] = value
	}
	return copy
}
