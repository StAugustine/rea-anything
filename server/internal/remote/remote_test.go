package remote

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParseLinkAcceptsAnyHTTPSLinkOnPort443(t *testing.T) {
	for _, pair := range [][2]string{
		{" https://github.com/wquguru/cicada/releases/download/v1.10.1/Cicada%20Setup_1.10.1.exe ", "https://github.com/wquguru/cicada/releases/download/v1.10.1/Cicada%20Setup_1.10.1.exe"},
		{"https://downloads.example.org/app.apk?token=abc&v=2", "https://downloads.example.org/app.apk?token=abc&v=2"},
		{"https://example.org:443/a.dmg#section", "https://example.org:443/a.dmg"},
		{"https://8.8.8.8/file.bin", "https://8.8.8.8/file.bin"},
	} {
		raw, want := pair[0], pair[1]
		link, err := ParseLink(raw)
		if err != nil || link.String() != want {
			t.Errorf("%q: %v %v", raw, link.target, err)
		}
	}
	for _, bad := range []string{
		"",
		"http://example.org/f",
		"ftp://example.org/f",
		"file:///etc/passwd",
		"//example.org/f",
		"example.org/f",
		"https:///f",
		"https://example.org:8443/f",
		"https://example.org:80/f",
		"https://example.org:/f",
		"https://user:pass@example.org/f",
		"https://user@example.org/f",
		"https://127.0.0.1/f",
		"https://10.0.0.5/f",
		"https://100.100.100.200/f",
		"https://169.254.169.254/latest/meta-data",
		"https://[::1]/f",
		"https://[fd7a:115c:a1e0::1]/f",
		"https://[fe80::1%25eth0]/f",
		"https://example.org/a b",
		"https://example.org/a\nb",
		"https:example.org",
		"https://example.org/" + strings.Repeat("a", 2100),
	} {
		if link, err := ParseLink(bad); !errors.Is(err, ErrBadLink) {
			t.Errorf("%q parsed as %v (%v)", bad, link.target, err)
		}
	}
}

func TestPublicHTTPSRefusesEverythingThatIsNotAPublicAddressOnPort443(t *testing.T) {
	for _, good := range []string{"140.82.112.3:443", "[2606:50c0:8000::154]:443", "8.8.8.8:443"} {
		if err := PublicHTTPS(netip.MustParseAddrPort(good)); err != nil {
			t.Errorf("%s refused: %v", good, err)
		}
	}
	for _, bad := range []string{
		"140.82.112.3:80", "140.82.112.3:22", "127.0.0.1:443", "10.0.0.5:443", "172.17.0.1:443", "192.168.1.1:443", "169.254.169.254:443",
		"100.64.0.1:443", "100.100.100.200:443", "0.0.0.0:443", "198.18.0.1:443", "224.0.0.1:443", "255.255.255.255:443", "[::1]:443", "[::]:443", "[fd00::1]:443",
		"[fd7a:115c:a1e0::1]:443", "[fe80::1]:443", "[fec0::1]:443", "[::ffff:127.0.0.1]:443", "[::ffff:10.0.0.1]:443", "[::7f00:1]:443",
		"[64:ff9b::a00:1]:443", "[2001:0:4136:e378:8000:63bf:3fff:fdd2]:443", "[2002:a00:1::]:443", "[ff02::1]:443",
	} {
		if err := PublicHTTPS(netip.MustParseAddrPort(bad)); !errors.Is(err, ErrPrivateAddress) {
			t.Errorf("%s allowed (%v)", bad, err)
		}
	}
}

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return server
}

func fetcherFor(t *testing.T, hosts map[string]*httptest.Server) *Fetcher {
	t.Helper()
	var first *httptest.Server
	for _, server := range hosts {
		first = server
		break
	}
	transport, _ := first.Client().Transport.(*http.Transport)
	config := transport.TLSClientConfig.Clone()
	for _, server := range hosts {
		config.RootCAs.AddCert(server.Certificate())
	}
	dialer := &net.Dialer{Timeout: time.Second}
	fetcher := &Fetcher{
		MaxBytes: 1 << 20, Timeout: 5 * time.Second, TLS: config,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			server, found := hosts[host]
			if !found {
				return nil, ErrPrivateAddress
			}
			parsed, _ := url.Parse(server.URL)
			return dialer.DialContext(ctx, network, parsed.Host)
		},
	}
	return fetcher.Ready(1)
}

func link(t *testing.T, raw string) Link {
	t.Helper()
	parsed, err := ParseLink(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestOpenFollowsHTTPSRedirectsAnywhereAndSendsNoCredentials(t *testing.T) {
	files := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("User-Agent") != agent {
			http.Error(w, "unexpected headers", http.StatusTeapot)
			return
		}
		if r.URL.Path == "/named" {
			w.Header().Set(dispositionHeader, `attachment; filename="../Real App.apk"`)
		}
		_, _ = io.WriteString(w, "payload")
	})
	destination := "https://example.com/blob/app.bin?sig=1"
	origin := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/o/app.bin" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, destination, http.StatusFound)
	})
	fetcher := fetcherFor(t, map[string]*httptest.Server{"origin.example.com": origin, "example.com": files})
	start := link(t, "https://origin.example.com/o/app.bin")
	download, err := fetcher.Open(context.Background(), start)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(download)
	if err != nil || string(body) != "payload" || download.Filename != "app.bin" || download.Size != 7 {
		t.Fatalf("%q %v %+v", body, err, download)
	}
	if _, err := fetcher.Open(context.Background(), start); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second download started while the first was open: %v", err)
	}
	if err := download.Close(); err != nil {
		t.Fatal(err)
	}
	destination = "https://example.com/named"
	if download, err = fetcher.Open(context.Background(), start); err != nil || download.Filename != "Real App.apk" || download.Close() != nil {
		t.Fatalf("disposition name not used: %+v %v", download, err)
	}
	for _, refused := range []string{"http://example.com/blob", "https://example.com:8443/blob", "https://user:pw@example.com/blob", "https://127.0.0.1/blob"} {
		destination = refused
		_, err := fetcher.Open(context.Background(), start)
		if !errors.Is(err, ErrForbiddenHost) {
			t.Fatalf("followed a redirect to %s: %v", refused, err)
		}
		if strings.Contains(err.Error(), "origin.example.com") || strings.Contains(err.Error(), "blob") {
			t.Fatalf("the error names the link: %v", err)
		}
	}
	if _, err := fetcher.Open(context.Background(), link(t, "https://origin.example.com/missing?token=s3cret")); !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("%v", err)
	}
	if download, err = fetcher.Open(context.Background(), link(t, "https://unknown.example.com/x")); !errors.Is(err, ErrPrivateAddress) || download != nil || strings.Contains(err.Error(), "unknown") {
		t.Fatalf("slot was not released after failures, or the link leaked: %v", err)
	}
}

func TestOpenRefusesPrivateAddressesLoopsAndOversizedFiles(t *testing.T) {
	origin := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/loop":
			http.Redirect(w, r, r.URL.Path, http.StatusFound)
		case "/huge":
			w.Header().Set("Content-Length", "2097152")
			w.WriteHeader(http.StatusOK)
		default:
			_, _ = io.WriteString(w, "ok")
		}
	})
	fetcher := fetcherFor(t, map[string]*httptest.Server{"example.com": origin})
	if _, err := fetcher.Open(context.Background(), link(t, "https://example.com/loop")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("redirect loop: %v", err)
	}
	if _, err := fetcher.Open(context.Background(), link(t, "https://example.com/huge")); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized: %v", err)
	}
	if download, err := fetcher.Open(context.Background(), link(t, "https://example.com/")); err != nil || download.Filename != fallbackFilename || download.Close() != nil {
		t.Fatalf("no name in the link: %+v %v", download, err)
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fetcher.Open(stopped, link(t, "https://example.com/ok")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("cancelled: %v", err)
	}
	if download, err := fetcher.Open(context.Background(), link(t, "https://example.com/ok")); err != nil || download.Close() != nil {
		t.Fatalf("slot leaked: %v", err)
	}
	guarded := New(1<<20, 5*time.Second, 1)
	if _, err := guarded.Open(context.Background(), link(t, "https://localhost/app.apk")); !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("connected to a loopback address: %v", err)
	}
	if _, err := guarded.Open(context.Background(), Link{}); !errors.Is(err, ErrBadLink) {
		t.Fatalf("empty link: %v", err)
	}
}
