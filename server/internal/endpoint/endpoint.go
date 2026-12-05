package endpoint

import (
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	KindDomain = "domain"
	KindIP     = "ip"

	MaxEndpoints = 200

	confidenceObserved    = "observed"
	confidenceInferred    = "inferred"
	confidenceSpeculative = "speculative"

	minPrivateLabels = 3
	minIPv6Groups    = 2
	minIPv6Length    = 6
	versionLookback  = 24
	packageLookback  = 32
)

type Source struct {
	Finding    int
	Confidence string
	Texts      []string
}

type Endpoint struct {
	Host       string   `json:"host"`
	Kind       string   `json:"kind"`
	Private    bool     `json:"private,omitempty"`
	Operator   string   `json:"operator,omitempty"`
	Schemes    []string `json:"schemes,omitempty"`
	Ports      []int    `json:"ports,omitempty"`
	Confidence string   `json:"confidence"`
	Findings   []int    `json:"findings"`
}

type mention struct {
	host   string
	kind   string
	scheme string
	port   int
}

var (
	urlPattern   = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*)://(?:[^\s/@]*@)?(\[[0-9a-f:.]+\]|[a-z0-9._-]+)(?::(\d{1,5}))?`)
	wordPattern  = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9.-]*[A-Za-z0-9]`)
	ipv4Pattern  = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
	ipv6Pattern  = regexp.MustCompile(`[0-9A-Fa-f]{0,4}(?::[0-9A-Fa-f]{0,4}){2,7}`)
	portPattern  = regexp.MustCompile(`^:(\d{1,5})`)
	labelPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9_-]{0,61}[a-z0-9])?$`)
	packageWords = regexp.MustCompile(`(?i)(?:package|android:name|applicationid|包名)\s*[:=：]?\s*["'“]?$`)
	versionWords = regexp.MustCompile(`(?i)(?:version|ver|build|sdk|版本号?|内部版本)\s*[:=：]?\s*$`)

	networkSchemes = set("http", "https", "ws", "wss", "ftp", "ftps", "sftp", "ssh", "tcp", "udp", "tls", "ssl",
		"mqtt", "mqtts", "amqp", "amqps", "grpc", "grpcs", "rtmp", "rtmps", "rtsp", "redis", "rediss",
		"mongodb", "mongodb+srv", "postgres", "postgresql", "mysql", "smtp", "smtps", "imap", "imaps",
		"pop3", "pop3s", "irc", "ircs", "ldap", "ldaps", "socks", "socks4", "socks5", "socks5h", "stun", "turn", "turns",
		"telnet", "nats", "kafka", "quic", "dns")

	publicSuffixes = set("com", "net", "org", "edu", "gov", "mil", "int", "info", "biz", "pro",
		"io", "ai", "app", "dev", "cloud", "tech", "online", "site", "top", "xyz", "link", "live", "me", "co",
		"tv", "gg", "ly", "to", "fm", "im", "la", "cn", "hk", "tw", "mo", "jp", "kr", "sg", "my", "th", "vn",
		"id", "ph", "au", "nz", "ca", "us", "uk", "de", "fr", "it", "es", "nl", "be", "ch", "at", "se",
		"no", "dk", "fi", "ru", "ua", "br", "mx", "ar", "eu", "asia", "icu", "vip", "shop", "store", "blog",
		"news", "page", "space", "website", "network", "digital", "games", "run", "one", "world", "work",
		"club", "today", "art", "fun", "wiki", "email", "host", "services", "systems", "software", "tools")

	privateSuffixes = []string{".local", ".internal", ".lan", ".corp", ".intranet", ".localdomain", ".home.arpa"}

	reservedSuffixes = []string{".example", ".test", ".invalid"}
	reservedHosts    = set("example.com", "example.net", "example.org")

	packageRoots = set("com", "org", "net", "edu", "gov", "io", "cn", "de", "uk", "fr", "jp", "kr", "ru",
		"java", "javax", "jdk", "sun", "android", "androidx", "dalvik", "kotlin", "kotlinx", "scala", "groovy")

	confidenceRank = map[string]int{confidenceObserved: 0, confidenceInferred: 1, confidenceSpeculative: 2}
)

func set(values ...string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}

type sighting struct {
	found  mention
	source Source
}

func Collect(sources []Source) []Endpoint {
	var sightings []sighting
	packages := map[string]bool{}
	for _, source := range sources {
		for _, text := range source.Texts {
			found, named := extract(text)
			for _, item := range found {
				sightings = append(sightings, sighting{found: item, source: source})
			}
			for _, name := range named {
				packages[name] = true
			}
		}
	}
	byHost := map[string]*Endpoint{}
	for _, seen := range sightings {
		if seen.found.scheme == "" && packages[seen.found.host] {
			continue
		}
		add(byHost, seen.found, seen.source)
	}
	out := make([]Endpoint, 0, len(byHost))
	for _, item := range byHost {
		sort.Strings(item.Schemes)
		sort.Ints(item.Ports)
		sort.Ints(item.Findings)
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool { return less(out[i], out[j]) })
	if len(out) > MaxEndpoints {
		out = out[:MaxEndpoints]
	}
	return out
}

func less(a, b Endpoint) bool {
	if a.Private != b.Private {
		return !a.Private
	}
	if ra, rb := rank(a.Confidence), rank(b.Confidence); ra != rb {
		return ra < rb
	}
	if len(a.Findings) != len(b.Findings) {
		return len(a.Findings) > len(b.Findings)
	}
	return a.Host < b.Host
}

func rank(confidence string) int {
	if value, known := confidenceRank[confidence]; known {
		return value
	}
	return len(confidenceRank)
}

func add(byHost map[string]*Endpoint, found mention, source Source) {
	item, seen := byHost[found.host]
	if !seen {
		item = &Endpoint{Host: found.host, Kind: found.kind, Private: isPrivate(found), Confidence: source.Confidence, Findings: []int{}}
		if found.kind == "domain" {
			item.Operator = OperatorOf(found.host)
		}
		byHost[found.host] = item
	}
	if rank(source.Confidence) < rank(item.Confidence) {
		item.Confidence = source.Confidence
	}
	if !slices.Contains(item.Findings, source.Finding) {
		item.Findings = append(item.Findings, source.Finding)
	}
	if found.scheme != "" && !slices.Contains(item.Schemes, found.scheme) {
		item.Schemes = append(item.Schemes, found.scheme)
	}
	if found.port > 0 && !slices.Contains(item.Ports, found.port) {
		item.Ports = append(item.Ports, found.port)
	}
}

func extract(text string) ([]mention, []string) {
	var out []mention
	rest := []byte(text)
	for _, match := range urlPattern.FindAllStringSubmatchIndex(text, -1) {
		if found, ok := fromURL(text, match); ok {
			out = append(out, found)
		}
		for i := match[0]; i < match[1]; i++ {
			rest[i] = ' '
		}
		blankPath(rest, match[1])
	}
	remaining := string(rest)
	out = append(out, bareIPv4(remaining)...)
	out = append(out, bareIPv6(remaining)...)
	domains, packages := bareDomains(remaining)
	out = append(out, domains...)
	return out, packages
}

func blankPath(text []byte, from int) {
	for i := from; i < len(text) && !isSpace(text[i]) && text[i] < utf8.RuneSelf && !strings.ContainsRune(`"'<>()`, rune(text[i])); i++ {
		text[i] = ' '
	}
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func fromURL(text string, match []int) (mention, bool) {
	scheme := strings.ToLower(text[match[2]:match[3]])
	if !networkSchemes[scheme] {
		return mention{}, false
	}
	host := strings.TrimSuffix(strings.ToLower(text[match[4]:match[5]]), ".")
	port := 0
	if match[6] >= 0 {
		port = parsePort(text[match[6]:match[7]])
	}
	if strings.HasPrefix(host, "[") {
		address, err := netip.ParseAddr(strings.Trim(host, "[]"))
		if err != nil || !address.Is6() {
			return mention{}, false
		}
		return mention{host: address.String(), kind: KindIP, scheme: scheme, port: port}, true
	}
	if address, err := netip.ParseAddr(host); err == nil && address.Is4() {
		return mention{host: address.String(), kind: KindIP, scheme: scheme, port: port}, true
	}
	if host != "localhost" && !validDomain(host) {
		return mention{}, false
	}
	return mention{host: host, kind: KindDomain, scheme: scheme, port: port}, true
}

func parsePort(digits string) int {
	value, err := strconv.Atoi(digits)
	if err != nil || value < 1 || value > 65535 {
		return 0
	}
	return value
}

func validDomain(host string) bool {
	labels := strings.Split(host, ".")
	if len(labels) < 2 || reserved(host) {
		return false
	}
	for _, label := range labels {
		if !labelPattern.MatchString(label) {
			return false
		}
	}
	return !allDigits(labels[len(labels)-1])
}

func reserved(host string) bool {
	if reservedHosts[host] {
		return true
	}
	for _, suffix := range reservedSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func allDigits(text string) bool {
	return strings.IndexFunc(text, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
}

func bareDomains(text string) ([]mention, []string) {
	var out []mention
	var packages []string
	for _, span := range wordPattern.FindAllStringIndex(text, -1) {
		start, end := span[0], span[1]
		if blockedBefore(text, start, "@./\\_$:-") || blockedAfterWord(text, end) {
			continue
		}
		host := text[start:end]
		if host != strings.ToLower(host) || !validDomain(host) {
			continue
		}
		port := portAfter(text, end)
		labels := strings.Split(host, ".")
		if packageRoots[labels[0]] {
			continue
		}
		if namedAsPackage(text, start) {
			packages = append(packages, host)
			continue
		}
		if privateDomain(host) {
			if len(labels) < minPrivateLabels && port == 0 {
				continue
			}
		} else if !publicSuffixes[labels[len(labels)-1]] {
			continue
		}
		out = append(out, mention{host: host, kind: KindDomain, port: port})
	}
	return out, packages
}

func namedAsPackage(text string, start int) bool {
	return packageWords.MatchString(text[max(0, start-packageLookback):start])
}

func blockedBefore(text string, start int, blocked string) bool {
	if start == 0 {
		return false
	}
	previous, _ := utf8.DecodeLastRuneInString(text[:start])
	return strings.ContainsRune(blocked, previous) || isWordRune(previous)
}

func blockedAfterWord(text string, end int) bool {
	if end >= len(text) {
		return false
	}
	next, size := utf8.DecodeRuneInString(text[end:])
	switch next {
	case '.':
		after, _ := utf8.DecodeRuneInString(text[end+size:])
		return end+size < len(text) && (isWordRune(after) || after == '<' || after == '(')
	case '-', '_', '$', '(', '<', '@':
		return true
	default:
		return isWordRune(next)
	}
}

func isWordRune(r rune) bool {
	return r < utf8.RuneSelf && (r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r))
}

func portAfter(text string, end int) int {
	match := portPattern.FindStringSubmatch(text[end:])
	if match == nil {
		return 0
	}
	after := end + len(match[0])
	if after < len(text) {
		next, _ := utf8.DecodeRuneInString(text[after:])
		if isWordRune(next) || next == ':' || next == '.' && after+1 < len(text) && isWordRune(rune(text[after+1])) {
			return 0
		}
	}
	return parsePort(match[1])
}

func bareIPv4(text string) []mention {
	var out []mention
	for _, span := range ipv4Pattern.FindAllStringIndex(text, -1) {
		start, end := span[0], span[1]
		if blockedBefore(text, start, ".:/-") || blockedAfterWord(text, end) || afterVersionWord(text, start) {
			continue
		}
		address, err := netip.ParseAddr(text[start:end])
		if err != nil || !hostAddress(address) {
			continue
		}
		out = append(out, mention{host: address.String(), kind: KindIP, port: portAfter(text, end)})
	}
	return out
}

func hostAddress(address netip.Addr) bool {
	octets := address.As4()
	return octets[0] != 0 && octets[0] != 255 && octets[3] != 0
}

func afterVersionWord(text string, start int) bool {
	from := max(0, start-versionLookback)
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	return versionWords.MatchString(text[from:start])
}

func bareIPv6(text string) []mention {
	var out []mention
	for _, span := range ipv6Pattern.FindAllStringIndex(text, -1) {
		start, end := span[0], span[1]
		candidate := text[start:end]
		if len(candidate) < minIPv6Length || blockedBefore(text, start, ":.") || blockedAfterWord(text, end) {
			continue
		}
		groups := 0
		for _, group := range strings.Split(candidate, ":") {
			if group != "" {
				groups++
			}
		}
		address, err := netip.ParseAddr(candidate)
		if err != nil || !address.Is6() || groups < minIPv6Groups {
			continue
		}
		out = append(out, mention{host: address.String(), kind: KindIP})
	}
	return out
}

func privateDomain(host string) bool {
	if host == "localhost" {
		return true
	}
	for _, suffix := range privateSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

func isPrivate(found mention) bool {
	if found.kind == KindDomain {
		return privateDomain(found.host)
	}
	address, err := netip.ParseAddr(found.host)
	if err != nil {
		return false
	}
	return address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsUnspecified() ||
		address.IsLinkLocalMulticast() || sharedAddressSpace.Contains(address)
}
