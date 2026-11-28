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

type ruleCase struct {
	kind     string
	leaks    []string
	harmless []string
}

func TestRegionalAndCloudRules(t *testing.T) {
	slackHook := "https://hooks.slack.com/" + "services/T00000000/B00000000/" + strings.Repeat("x", 24)
	cases := []ruleCase{
		{
			kind: "phone",
			leaks: []string{
				"客服电话 13812345678，工作日接听",
				"tel:+8613912345678",
				"callback to +86 186-1234-5678 on failure",
				"mobile=8615012345678;",
				"contact 199 1234 5678",
			},
			harmless: []string{
				"timestamp 1700000000000 ms",
				"versionCode 12345678901",
				"build 138123456789",
				"offset 0x13812345678a",
				"sha1 a13812345678b2c4",
				"区号 010-12345678",
			},
		},
		{
			kind: "resident-id",
			leaks: []string{
				"身份证号 11010519491231002X 已实名",
				`{"idCard":"11010519491231002x"}`,
			},
			harmless: []string{
				"校验位不对的 110105194912310021",
				"订单号 110105194913310028",
				"serial 1101051949123100299",
				"hash 911010519491231002Xf",
			},
		},
		{
			kind: "aliyun-key",
			leaks: []string{
				"OSS client uses " + "LTAI" + "5tAbCdEfGhIjKlMnOpQrSt",
				"accessKeyId: " + "LTAI" + "abcdEFGH1234",
			},
			harmless: []string{
				"class LTAIHelper",
				"prefix LTAI is used by Alibaba Cloud",
				"field mLTAI5tAbCdEfGhIjKlMnOpQrSt",
			},
		},
		{
			kind: "tencent-key",
			leaks: []string{
				"COS SecretId " + "AKID" + "z8krbsJ5yKBZQpn74WFkmLPx3EXAMPLE",
			},
			harmless: []string{
				"enum AKID_TYPE",
				"the AKID prefix marks a Tencent Cloud SecretId",
			},
		},
		{
			kind: "aws-key",
			leaks: []string{
				"temporary " + "ASIA" + "IOSFODNN7EXAMPLE",
				"bedrock " + "ABIA" + "IOSFODNN7EXAMPLE",
			},
			harmless: []string{
				"constant AKIAEXAMPLE",
				"region ASIA_PACIFIC_SOUTHEAST_1",
				"lowercase akiaiosfodnn7example",
			},
		},
		{
			kind: "github-token",
			leaks: []string{
				"gho_" + strings.Repeat("a1B2", 9),
				"github_pat_" + strings.Repeat("a1B2_", 8),
			},
			harmless: []string{
				"ghp_short",
				"uses the github_pat_ prefix",
			},
		},
		{
			kind: "slack-token",
			leaks: []string{
				"xoxp-" + "123456789012-123456789012-abcdef",
				"xapp-" + "1-A0123456789-1234567890123-abcdef",
			},
			harmless: []string{
				"xoxb- is the bot token prefix",
				"package com.xapp.reader",
			},
		},
		{
			kind: "slack-webhook",
			leaks: []string{
				"posts crashes to " + slackHook,
			},
			harmless: []string{
				"see https://hooks.slack.com/ for incoming webhooks",
				"https://api.slack.com/messaging/webhooks",
			},
		},
	}
	redactor := New()
	for _, tc := range cases {
		for _, leak := range tc.leaks {
			got, count := redactor.Text(leak)
			if count != 1 || !strings.Contains(got, "[redacted:"+tc.kind+"]") {
				t.Errorf("%s: %q became %q (count %d)", tc.kind, leak, got, count)
			}
		}
		for _, text := range tc.harmless {
			if got, count := redactor.Text(text); got != text || count != 0 {
				t.Errorf("%s: harmless %q became %q (count %d)", tc.kind, text, got, count)
			}
		}
	}
}

func TestCloudSecretsAreCaughtByTheirFieldNames(t *testing.T) {
	inputs := map[string]string{
		`accessKeySecret = "` + strings.Repeat("Zq9", 10) + `"`:             strings.Repeat("Zq9", 10),
		`"SecretKey": "` + strings.Repeat("Hw7", 11) + `"`:                  strings.Repeat("Hw7", 11),
		`aws_secret_access_key=` + strings.Repeat("wJalrXUtnFEMI", 3) + `x`: strings.Repeat("wJalrXUtnFEMI", 3),
	}
	redactor := New()
	for input, secret := range inputs {
		if got, count := redactor.Text(input); count == 0 || strings.Contains(got, secret) {
			t.Errorf("%q became %q (count %d)", input, got, count)
		}
	}
}

func TestOneSecretIsRedactedOnce(t *testing.T) {
	inputs := map[string]string{
		"api_key: " + "AKIA" + "IOSFODNN7EXAMPLE":               "api_key: [redacted:aws-key]",
		`"token": "` + "ghp_" + strings.Repeat("a1B2", 9) + `"`: `"token": "[redacted:github-token]"`,
		"password=[redacted:platform-secret] next":              "password=[redacted:platform-secret] next",
	}
	redactor := New()
	for input, want := range inputs {
		if got, count := redactor.Text(input); got != want || count > 1 {
			t.Errorf("%q became %q (count %d), want %q", input, got, count, want)
		}
	}
}
