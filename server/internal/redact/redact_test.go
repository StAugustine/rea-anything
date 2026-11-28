package redact

import (
	"strings"
	"testing"
)

func TestSecretsAreRemoved(t *testing.T) {
	cases := map[string]struct {
		input  string
		secret string
		kind   string
	}{
		"rsa private key":   {"key:\n-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA7\nabc\n-----END RSA PRIVATE KEY-----\ntail", "MIIEowIBAAKCAQEA7", "private-key"},
		"pkcs8 private key": {"-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBg\n-----END PRIVATE KEY-----", "MIIEvQIBADANBg", "private-key"},
		"truncated key":     {"-----BEGIN EC PRIVATE KEY-----\nMHcCAQEEIBsecretbody", "MHcCAQEEIBsecretbody", "private-key"},
		"certificate":       {"-----BEGIN CERTIFICATE-----\nMIIDdzCCAl+gAwIBAgIE\n-----END CERTIFICATE-----", "MIIDdzCCAl", "certificate"},
		"url credentials":   {"endpoint https://admin:hunter2pass@api.example.com/v1", "hunter2pass", "url-credentials"},
		"jwt":               {"token eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTYifQ.SflKxwRJSMeKKF2QT4fwpM", "SflKxwRJSMeKKF2QT4fwpM", "jwt"},
		"aws key":           {"id AKIAIOSFODNN7EXAMPLE used", "AKIAIOSFODNN7EXAMPLE", "aws-key"},
		"google key":        {"maps AIzaSyA1234567890abcdefghijklmnopqrstuv", "AIzaSyA1234567890abcdefghijklmnopqrstuv", "google-key"},
		"github token":      {"ghp_abcdefghijklmnopqrstuvwxyz0123456789", "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "github-token"},
		"gitlab token":      {"glpat-abcdefghij0123456789", "glpat-abcdefghij0123456789", "gitlab-token"},
		"slack token":       {"xoxb-123456789012-abcdefghijkl", "xoxb-123456789012-abcdefghijkl", "slack-token"},
		"stripe key":        {"sk_live_abcdefghijklmnop1234", "sk_live_abcdefghijklmnop1234", "stripe-key"},
		"sendgrid key":      {"SG.abcdefghijklmnopqrst.uvwxyzABCDEFGHIJKLMNOP", "abcdefghijklmnopqrst", "sendgrid-key"},
		"generic sk key":    {"model key sk-proj-abcdefghijklmnopqrstuvwx", "sk-proj-abcdefghijklmnopqrstuvwx", "api-key"},
		"bearer header":     {"Authorization: Bearer abcdef0123456789abcdef", "abcdef0123456789abcdef", "bearer-token"},
		"password field":    {`String password = "S3cretPassw0rd!";`, "S3cretPassw0rd!", "secret-value"},
		"api key json":      {`{"api_key": "9f8e7d6c5b4a39281706"}`, "9f8e7d6c5b4a39281706", "secret-value"},
		"client secret":     {"client_secret=zzTopSecretValue99&grant", "zzTopSecretValue99", "secret-value"},
		"email":             {"contact jane.doe+dev@example.co.uk for access", "jane.doe+dev@example.co.uk", "email"},
		"rfc1918 ten":       {"connects to 10.20.30.40:8443 on start", "10.20.30.40", "private-address"},
		"rfc1918 172":       {"gateway 172.16.5.9", "172.16.5.9", "private-address"},
		"rfc1918 192":       {"http://192.168.1.10/admin", "192.168.1.10", "private-address"},
		"loopback":          {"debug server at 127.0.0.1:5000", "127.0.0.1", "private-address"},
		"link local":        {"metadata 169.254.169.254", "169.254.169.254", "private-address"},
		"ipv6 ula":          {"peer fd12:3456:789a::1 reachable", "fd12:3456:789a::1", "private-address"},
		"internal host":     {"calls https://billing.prod.internal:8080/pay", "billing.prod.internal", "private-address"},
		"localhost":         {"dev endpoint http://localhost:3000/api", "localhost:3000", "private-address"},
	}
	redactor := New()
	for name, tc := range cases {
		got, count := redactor.Text(tc.input)
		if strings.Contains(got, tc.secret) {
			t.Errorf("%s: secret survived in %q", name, got)
		}
		if count == 0 || !strings.Contains(got, "[redacted:"+tc.kind+"]") {
			t.Errorf("%s: want kind %s, got %q (count %d)", name, tc.kind, got, count)
		}
	}
}

func TestOrdinaryAnalysisTextIsUnchanged(t *testing.T) {
	inputs := []string{
		"Package org.woheller69.level 3.5 (versionCode 35), minSdk 15, targetSdk 35",
		"APK SHA-256 fbe2fa19b05adc4d1335f7a2456c138b8483b643746c45dee6c6fb14ca7a6db8",
		"evidence ev_4585548221e830e07a07c1119d9d53b8957450e4f12f45af85e62abae6d43717",
		"Level.onCreate calls getWindow().addFlags(128); see OrientationProvider.onSensorChanged",
		"Declares android.permission.WAKE_LOCK and no INTERNET permission",
		"Public DNS 8.8.8.8 and 172.32.0.1 and 11.0.0.1 are not private ranges",
		"Opens https://github.com/woheller69/level via ACTION_VIEW",
		"Reads the bip_rate preference; author: woheller69; token count 12",
		"Uses SharedPreferences keys pitch.TOP, roll.TOP and balance.TOP",
		"The app stores a password hash; the secret is never logged.",
		"Fields: password, username and token, refreshInterval are read from the form",
		"Version 10.2.3 of the library, build 192.168 (not an address)",
	}
	redactor := New()
	for _, input := range inputs {
		if got, count := redactor.Text(input); got != input || count != 0 {
			t.Errorf("changed %q to %q (count %d)", input, got, count)
		}
	}
}

func TestSurroundingTextIsKept(t *testing.T) {
	got, count := New().Text(`config.put("apiKey", "9f8e7d6c5b4a39281706"); server = "10.0.0.5"; done`)
	if count != 2 || !strings.HasPrefix(got, `config.put("apiKey", "`) || !strings.HasSuffix(got, `; done`) {
		t.Fatalf("%q count %d", got, count)
	}
}

func TestKnownLiteralsAreAlwaysRemoved(t *testing.T) {
	redactor := New("platform-key-value-1", "short", "", "platform-key-value-1-extended")
	got, count := redactor.Text("leak platform-key-value-1-extended and platform-key-value-1 and short")
	if strings.Contains(got, "platform-key-value") || count != 2 || !strings.Contains(got, "short") {
		t.Fatalf("%q count %d", got, count)
	}
}
