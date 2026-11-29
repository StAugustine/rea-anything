package remote

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"
)

const (
	maxLinkBytes     = 2048
	maxSegmentBytes  = 255
	maxRedirects     = 5
	httpsPort        = 443
	connectTimeout   = 10 * time.Second
	handshakeTimeout = 10 * time.Second
	headerTimeout    = 30 * time.Second
	agent            = "rea-anything-fetch"
	linkSegments     = 7
)

var (
	ErrBadLink        = errors.New("not a GitHub release download link")
	ErrForbiddenHost  = errors.New("redirected outside the allowed hosts")
	ErrPrivateAddress = errors.New("refusing to connect to a non-public address")
	ErrUnavailable    = errors.New("the file could not be downloaded")
	ErrTooLarge       = errors.New("the file exceeds the size limit")
	ErrBusy           = errors.New("too many downloads are running")
)

var accountName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

func DefaultHosts() []string {
	return []string{"github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"}
}

type Link struct {
	Owner string
	Repo  string
	Tag   string
	File  string
}

func plainSegment(value string) bool {
	if value == "" || value == "." || value == ".." || len(value) > maxSegmentBytes || strings.ContainsAny(value, `/\`) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return false
		}
	}
	return true
}

func ParseLink(raw string) (Link, error) {
	if len(raw) > maxLinkBytes {
		return Link{}, fmt.Errorf("%w: too long", ErrBadLink)
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Link{}, fmt.Errorf("%w: unreadable", ErrBadLink)
	}
	if parsed.Scheme != "https" || parsed.Host != "github.com" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.Opaque != "" {
		return Link{}, fmt.Errorf("%w: only https://github.com links without a query are read", ErrBadLink)
	}
	parts := strings.Split(parsed.EscapedPath(), "/")
	if len(parts) != linkSegments || parts[0] != "" || parts[3] != "releases" || parts[4] != "download" {
		return Link{}, fmt.Errorf("%w: expected /owner/repo/releases/download/tag/file", ErrBadLink)
	}
	decoded := make([]string, 0, len(parts))
	for _, part := range parts {
		value, err := url.PathUnescape(part)
		if err != nil {
			return Link{}, fmt.Errorf("%w: bad escape", ErrBadLink)
		}
		decoded = append(decoded, value)
	}
	link := Link{Owner: decoded[1], Repo: decoded[2], Tag: decoded[5], File: decoded[6]}
	if !accountName.MatchString(link.Owner) || !accountName.MatchString(link.Repo) || link.Repo == "." || link.Repo == ".." || !plainSegment(link.Tag) || !plainSegment(link.File) {
		return Link{}, fmt.Errorf("%w: bad owner, repository, tag or file name", ErrBadLink)
	}
	return link, nil
}

func (l Link) path() string {
	return "/" + strings.Join([]string{url.PathEscape(l.Owner), url.PathEscape(l.Repo), "releases", "download", url.PathEscape(l.Tag), url.PathEscape(l.File)}, "/")
}

func PublicHTTPS(peer netip.AddrPort) error {
	addr := peer.Addr().Unmap()
	if peer.Port() != httpsPort {
		return fmt.Errorf("%w: port %d", ErrPrivateAddress, peer.Port())
	}
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsInterfaceLocalMulticast() {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, addr)
	}
	for _, block := range reserved {
		if block.Contains(addr) {
			return fmt.Errorf("%w: %s", ErrPrivateAddress, addr)
		}
	}
	return nil
}

type Fetcher struct {
	Origin   string
	Hosts    []string
	MaxBytes int64
	Timeout  time.Duration
	Guard    func(netip.AddrPort) error
	TLS      *tls.Config

	slots  chan struct{}
	client *http.Client
}

func New(maxBytes int64, timeout time.Duration, concurrent int) *Fetcher {
	return (&Fetcher{Origin: "https://github.com", Hosts: DefaultHosts(), MaxBytes: maxBytes, Timeout: timeout, Guard: PublicHTTPS}).Ready(concurrent)
}

func (f *Fetcher) allowed(target *url.URL) error {
	if target.Scheme != "https" || target.User != nil {
		return fmt.Errorf("%w: %s", ErrForbiddenHost, target.Scheme)
	}
	for _, host := range f.Hosts {
		if target.Host == host {
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrForbiddenHost, target.Host)
}

func (f *Fetcher) Ready(concurrent int) *Fetcher {
	dialer := &net.Dialer{
		Timeout: connectTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			peer, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrPrivateAddress, address)
			}
			return f.Guard(peer)
		},
	}
	f.slots = make(chan struct{}, concurrent)
	f.client = &http.Client{
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSClientConfig:       f.TLS,
			TLSHandshakeTimeout:   handshakeTimeout,
			ResponseHeaderTimeout: headerTimeout,
			DisableKeepAlives:     true,
			DisableCompression:    true,
		},
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("%w: too many redirects", ErrUnavailable)
			}
			return f.allowed(next.URL)
		},
	}
	return f
}

type Download struct {
	Filename string
	Size     int64
	body     io.ReadCloser
	release  func()
}

func (d *Download) Read(buffer []byte) (int, error) { return d.body.Read(buffer) }

func (d *Download) Close() error {
	err := d.body.Close()
	d.release()
	return err
}

func (f *Fetcher) Open(ctx context.Context, link Link) (*Download, error) {
	select {
	case f.slots <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	ctx, cancel := context.WithTimeout(ctx, f.Timeout)
	release := func() {
		cancel()
		<-f.slots
	}
	target, err := url.Parse(f.Origin + link.path())
	if err != nil {
		release()
		return nil, fmt.Errorf("%w: %w", ErrBadLink, err)
	}
	if err := f.allowed(target); err != nil {
		release()
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		release()
		return nil, fmt.Errorf("%w: %w", ErrBadLink, err)
	}
	request.Header.Set("User-Agent", agent)
	request.Header.Set("Accept", "application/octet-stream")
	response, err := f.client.Do(request)
	if err != nil {
		release()
		if errors.Is(err, ErrForbiddenHost) || errors.Is(err, ErrPrivateAddress) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if response.StatusCode != http.StatusOK {
		release()
		return nil, errors.Join(fmt.Errorf("%w: status %d", ErrUnavailable, response.StatusCode), response.Body.Close())
	}
	if response.ContentLength > f.MaxBytes {
		release()
		return nil, errors.Join(fmt.Errorf("%w: %d bytes announced", ErrTooLarge, response.ContentLength), response.Body.Close())
	}
	return &Download{Filename: link.File, Size: response.ContentLength, body: response.Body, release: release}, nil
}
