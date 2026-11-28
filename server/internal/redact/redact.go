package redact

import (
	"regexp"
	"sort"
	"strings"
)

const minLiteralLength = 8

type rule struct {
	kind        string
	pattern     *regexp.Regexp
	replacement string
}

func marker(kind string) string {
	return "[redacted:" + kind + "]"
}

func whole(kind, expression string) rule {
	return rule{kind: kind, pattern: regexp.MustCompile(expression), replacement: marker(kind)}
}

var rules = []rule{
	whole("private-key", `-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|\z)`),
	whole("certificate", `-----BEGIN CERTIFICATE-----[\s\S]*?(?:-----END CERTIFICATE-----|\z)`),
	{kind: "url-credentials", pattern: regexp.MustCompile(`\b([a-zA-Z][a-zA-Z0-9+.-]*://)[^\s/:@"']+:[^\s/@"']+@`), replacement: "${1}" + marker("url-credentials") + "@"},
	whole("jwt", `\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),
	whole("aws-key", `\b(?:AKIA|ASIA|AGPA|AIDA|AROA|ANPA)[A-Z0-9]{16}\b`),
	whole("google-key", `\bAIza[A-Za-z0-9_-]{35}`),
	whole("github-token", `\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,})`),
	whole("gitlab-token", `\bglpat-[A-Za-z0-9_-]{20,}`),
	whole("slack-token", `\bxox[abeoprs]-[A-Za-z0-9-]{10,}`),
	whole("stripe-key", `\b[rs]k_(?:live|test)_[A-Za-z0-9]{16,}`),
	whole("sendgrid-key", `\bSG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}`),
	whole("api-key", `\bsk-[A-Za-z0-9_-]{20,}`),
	{kind: "bearer-token", pattern: regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{16,}`), replacement: "${1}" + marker("bearer-token")},
	{
		kind:        "secret-value",
		pattern:     regexp.MustCompile(`(?i)\b([a-z0-9_.-]*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|authorization)[a-z0-9_.-]*["']?\s*[:=]\s*["']?)[^\s"',;)\]}]{8,}`),
		replacement: "${1}" + marker("secret-value"),
	},
	{
		kind:        "secret-value",
		pattern:     regexp.MustCompile(`(?i)(["'][a-z0-9_.-]*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|authorization)[a-z0-9_.-]*["']\s*,\s*["'])[^"']{8,}`),
		replacement: "${1}" + marker("secret-value"),
	},
	whole("email", `\b[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}\b`),
	whole("private-address", `\b(?:10\.\d{1,3}|192\.168|172\.(?:1[6-9]|2\d|3[01])|169\.254|127\.\d{1,3})\.\d{1,3}\.\d{1,3}(?::\d{1,5})?\b`),
	whole("private-address", `(?i)\bf[cd][0-9a-f]{2}(?::[0-9a-f]{0,4}){2,7}\b`),
	whole("private-address", `(?i)\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:internal|corp|lan|intranet|localdomain)\b(?::\d{1,5})?`),
	whole("private-address", `(?i)\blocalhost(?::\d{1,5})?\b`),
}

type Redactor struct {
	literals []string
}

func New(literals ...string) *Redactor {
	kept := make([]string, 0, len(literals))
	for _, literal := range literals {
		if len(literal) >= minLiteralLength {
			kept = append(kept, literal)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return len(kept[i]) > len(kept[j]) })
	return &Redactor{literals: kept}
}

func (r *Redactor) Text(text string) (string, int) {
	count := 0
	for _, literal := range r.literals {
		if found := strings.Count(text, literal); found > 0 {
			text = strings.ReplaceAll(text, literal, marker("platform-secret"))
			count += found
		}
	}
	for _, rule := range rules {
		matches := rule.pattern.FindAllStringIndex(text, -1)
		if len(matches) == 0 {
			continue
		}
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
		count += len(matches)
	}
	return text, count
}
