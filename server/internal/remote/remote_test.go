package remote

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParseLinkAcceptsOnlyReleaseDownloads(t *testing.T) {
	link, err := ParseLink(" https://github.com/wquguru/cicada/releases/download/v1.10.1/Cicada%20Setup_1.10.1.exe ")
	if err != nil || link != (Link{Owner: "wquguru", Repo: "cicada", Tag: "v1.10.1", File: "Cicada Setup_1.10.1.exe"}) {
		t.Fatalf("%+v %v", link, err)
	}
	if link.path() != "/wquguru/cicada/releases/download/v1.10.1/Cicada%20Setup_1.10.1.exe" {
		t.Fatal(link.path())
	}
	for _, bad := range []string{
		"",
		"http://github.com/o/r/releases/download/t/f",
		"https://github.com.evil.example/o/r/releases/download/t/f",
		"https://evil.example/o/r/releases/download/t/f",
		"https://github.com:8443/o/r/releases/download/t/f",
		"https://user:pass@github.com/o/r/releases/download/t/f",
		"https://github.com@evil.example/o/r/releases/download/t/f",
		"https://github.com/o/r/releases/download/t/f?x=1",
		"https://github.com/o/r/releases/download/t/f?",
		"https://github.com/o/r/releases/download/t/f#frag",
		"https://github.com/o/r/releases/download/t",
		"https://github.com/o/r/releases/download/t/f/extra",
		"https://github.com/o/r/archive/refs/heads/main.zip",
		"https://github.com/o/r/releases/latest/download/f",
		"https://github.com/o/r/releases/download/../f",
		"https://github.com/o/r/releases/download/t/..",
		"https://github.com/o/r/releases/download/t/%2e%2e",
		"https://github.com/o/r/releases/download/t/a%2Fb",
		"https://github.com/o/r/releases/download/t/a%5Cb",
		"https://github.com/o/r/releases/download/t/a%00b",
		"https://github.com/o/r/releases/download/t/a%0Ab",
		"https://github.com/o/r/releases/download/t/%zz",
		"https://github.com/-o/r/releases/download/t/f",
		"https://github.com/o/r%20x/releases/download/t/f",
		"https://github.com/o/../releases/download/t/f",
		"https://github.com//r/releases/download/t/f",
		"https://github.com/o/r/releases/download/t/" + strings.Repeat("a", 300),
		"https://github.com/o/r/releases/download/t/" + strings.Repeat("a/", 1100),
		"file:///etc/passwd",
		"//github.com/o/r/releases/download/t/f",
	} {
		if link, err := ParseLink(bad); !errors.Is(err, ErrBadLink) {
			t.Errorf("%q parsed as %+v (%v)", bad, link, err)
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
		"100.64.0.1:443", "0.0.0.0:443", "198.18.0.1:443", "224.0.0.1:443", "255.255.255.255:443", "[::1]:443", "[::]:443", "[fd00::1]:443",
		"[fe80::1]:443", "[::ffff:127.0.0.1]:443", "[::ffff:10.0.0.1]:443", "[64:ff9b::a00:1]:443", "[ff02::1]:443",
	} {
		if err := PublicHTTPS(netip.MustParseAddrPort(bad)); !errors.Is(err, ErrPrivateAddress) {
			t.Errorf("%s allowed (%v)", bad, err)
		}
	}
}

type site struct {
	server *httptest.Server
	host   string
}

func serve(t *testing.T, handler http.HandlerFunc) site {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return site{server: server, host: parsed.Host}
}

func fetcherFor(origin site, extraHosts ...string) *Fetcher {
	transport, _ := origin.server.Client().Transport.(*http.Transport)
	fetcher := &Fetcher{
		Origin: origin.server.URL, Hosts: append([]string{origin.host}, extraHosts...), MaxBytes: 1 << 20, Timeout: 5 * time.Second,
		Guard: func(netip.AddrPort) error { return nil }, TLS: transport.TLSClientConfig,
	}
	return fetcher.Ready(1)
}

var sample = Link{Owner: "o", Repo: "r", Tag: "v1", File: "app.bin"}

func TestOpenFollowsRedirectsOnlyToAllowedHostsAndSendsNoCredentials(t *testing.T) {
	files := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("User-Agent") != agent {
			http.Error(w, "unexpected headers", http.StatusTeapot)
			return
		}
		_, _ = io.WriteString(w, "payload")
	})
	elsewhere := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "internal") })
	destination := files.server.URL + "/blob"
	origin := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/o/r/releases/download/v1/app.bin" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, destination, http.StatusFound)
	})
	fetcher := fetcherFor(origin, files.host)
	fetcher.TLS.RootCAs.AddCert(files.server.Certificate())
	fetcher.TLS.RootCAs.AddCert(elsewhere.server.Certificate())
	download, err := fetcher.Open(context.Background(), sample)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(download)
	if err != nil || string(body) != "payload" || download.Filename != "app.bin" || download.Size != 7 {
		t.Fatalf("%q %v %+v", body, err, download)
	}
	if _, err := fetcher.Open(context.Background(), sample); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second download started while the first was open: %v", err)
	}
	if err := download.Close(); err != nil {
		t.Fatal(err)
	}
	destination = elsewhere.server.URL + "/secret"
	if _, err := fetcher.Open(context.Background(), sample); !errors.Is(err, ErrForbiddenHost) {
		t.Fatalf("followed a redirect to a host that is not allowed: %v", err)
	}
	destination = "http://" + files.host + "/blob"
	if _, err := fetcher.Open(context.Background(), sample); !errors.Is(err, ErrForbiddenHost) {
		t.Fatalf("followed a redirect to plain http: %v", err)
	}
	if _, err := fetcher.Open(context.Background(), Link{Owner: "o", Repo: "r", Tag: "v1", File: "missing"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("%v", err)
	}
	if download, err = fetcher.Open(context.Background(), sample); !errors.Is(err, ErrForbiddenHost) || download != nil {
		t.Fatalf("slot was not released after failures: %v", err)
	}
}

func TestOpenRefusesPrivateAddressesLoopsAndOversizedFiles(t *testing.T) {
	origin := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/o/r/releases/download/v1/loop":
			http.Redirect(w, r, r.URL.Path, http.StatusFound)
		case "/o/r/releases/download/v1/huge":
			w.Header().Set("Content-Length", "2097152")
			w.WriteHeader(http.StatusOK)
		default:
			_, _ = io.WriteString(w, "ok")
		}
	})
	fetcher := fetcherFor(origin)
	if _, err := fetcher.Open(context.Background(), Link{Owner: "o", Repo: "r", Tag: "v1", File: "loop"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("redirect loop: %v", err)
	}
	if _, err := fetcher.Open(context.Background(), Link{Owner: "o", Repo: "r", Tag: "v1", File: "huge"}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized: %v", err)
	}
	guarded := fetcherFor(origin)
	guarded.Guard = PublicHTTPS
	if _, err := guarded.Open(context.Background(), sample); !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("connected to a loopback address: %v", err)
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fetcher.Open(stopped, sample); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("cancelled: %v", err)
	}
	if download, err := fetcher.Open(context.Background(), sample); err != nil || download.Close() != nil {
		t.Fatalf("slot leaked: %v", err)
	}
	real := New(1<<20, time.Second, 2)
	if real.Origin != "https://github.com" || len(real.Hosts) != 3 || real.Guard == nil {
		t.Fatalf("%+v", real)
	}
}
