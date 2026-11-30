package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"rea-anything/server/internal/queue"
)

func proxies(t *testing.T, list string) []netip.Prefix {
	t.Helper()
	prefixes, err := ParseTrustedProxies(list)
	if err != nil {
		t.Fatal(err)
	}
	return prefixes
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name, proxies, header, peer string
		forwarded                   []string
		want                        string
	}{
		{"no proxies configured ignores the header", "", "X-Forwarded-For", "10.0.0.5:4000", []string{"203.0.113.1"}, "10.0.0.5"},
		{"no header configured ignores the header", "10.0.0.5", "", "10.0.0.5:4000", []string{"203.0.113.1"}, "10.0.0.5"},
		{"untrusted peer cannot forge", "10.0.0.5", "X-Forwarded-For", "198.51.100.9:4000", []string{"203.0.113.1"}, "198.51.100.9"},
		{"trusted peer is believed", "10.0.0.5", "X-Forwarded-For", "10.0.0.5:4000", []string{"203.0.113.1"}, "203.0.113.1"},
		{"client-supplied prefix is ignored", "10.0.0.5", "X-Forwarded-For", "10.0.0.5:4000", []string{"1.2.3.4, 203.0.113.1"}, "203.0.113.1"},
		{"trusted hops are skipped", "10.0.0.0/24", "X-Forwarded-For", "10.0.0.5:4000", []string{"1.2.3.4, 203.0.113.1, 10.0.0.7"}, "203.0.113.1"},
		{"repeated headers are joined", "10.0.0.0/24", "X-Forwarded-For", "10.0.0.5:4000", []string{"1.2.3.4", "203.0.113.1", "10.0.0.7"}, "203.0.113.1"},
		{"malformed hop falls back to the peer", "10.0.0.5", "X-Forwarded-For", "10.0.0.5:4000", []string{"203.0.113.1, nonsense"}, "10.0.0.5"},
		{"missing header falls back to the peer", "10.0.0.5", "X-Forwarded-For", "10.0.0.5:4000", nil, "10.0.0.5"},
		{"all hops trusted falls back to the peer", "10.0.0.0/24", "X-Forwarded-For", "10.0.0.5:4000", []string{"10.0.0.9"}, "10.0.0.5"},
		{"single-value header", "10.0.0.5", "CF-Connecting-IP", "10.0.0.5:4000", []string{"2001:db8::1"}, "2001:db8::1"},
		{"mapped peer matches an IPv4 proxy", "10.0.0.5", "X-Forwarded-For", "[::ffff:10.0.0.5]:4000", []string{"203.0.113.1"}, "203.0.113.1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := &API{TrustedIPHeader: c.header, TrustedProxies: proxies(t, c.proxies)}
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = c.peer
			for _, value := range c.forwarded {
				r.Header.Add("X-Forwarded-For", value)
				r.Header.Add("CF-Connecting-IP", value)
			}
			if got := api.clientIP(r); got != c.want {
				t.Fatalf("got %s want %s", got, c.want)
			}
		})
	}
}

func TestParseTrustedProxies(t *testing.T) {
	prefixes := proxies(t, " 10.0.0.5, 172.16.0.0/12 ,,2001:db8::/32")
	if len(prefixes) != 3 || prefixes[0].String() != "10.0.0.5/32" {
		t.Fatalf("%v", prefixes)
	}
	for _, bad := range []string{"web", "10.0.0.0/40", "10.0.0.5:80"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestForwardedAddressesAreCountedSeparately(t *testing.T) {
	f := newFixture(t)
	f.api.Limiter.Limits = queue.Limits{MaxQueued: 50, OwnerActive: 50, OwnerDaily: 50, IPHourly: 1, IPPlatformDaily: 500}
	f.api.TrustedIPHeader = DefaultForwardedHeader
	f.api.TrustedProxies = proxies(t, "127.0.0.1")
	for _, client := range []string{"203.0.113.1", "203.0.113.2"} {
		f.headers = map[string]string{DefaultForwardedHeader: client}
		if resp, data := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusCreated {
			t.Fatalf("first upload from %s: %d %s", client, resp.StatusCode, data)
		}
		if resp, _ := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("second upload from %s: %d", client, resp.StatusCode)
		}
	}
}

func TestDirectRequestsCannotForgeTheirAddress(t *testing.T) {
	f := newFixture(t)
	f.api.Limiter.Limits = queue.Limits{MaxQueued: 50, OwnerActive: 50, OwnerDaily: 50, IPHourly: 1, IPPlatformDaily: 500}
	f.api.TrustedIPHeader = DefaultForwardedHeader
	f.api.TrustedProxies = proxies(t, "10.0.0.5")
	f.headers = map[string]string{DefaultForwardedHeader: "203.0.113.1"}
	f.upload(t, "")
	f.headers = map[string]string{DefaultForwardedHeader: "203.0.113.2"}
	if resp, _ := f.post(t, "", "file", "app.apk", apk(t)); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("forged address escaped the limit: %d", resp.StatusCode)
	}
}
