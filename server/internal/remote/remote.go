package remote

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

const (
	maxLinkBytes      = 2048
	maxHostBytes      = 253
	maxFilenameBytes  = 255
	maxRedirects      = 5
	maxHeaderBytes    = 64 << 10
	httpsPort         = 443
	connectTimeout    = 10 * time.Second
	handshakeTimeout  = 10 * time.Second
	headerTimeout     = 30 * time.Second
	agent             = "rea-anything-fetch"
	fallbackFilename  = "download"
	dispositionHeader = "Content-Disposition"
)

var (
	ErrBadLink        = errors.New("not an https download link")
	ErrForbiddenHost  = errors.New("redirected to a link that is not allowed")
	ErrPrivateAddress = errors.New("refusing to connect to a non-public address")
	ErrUnavailable    = errors.New("the file could not be downloaded")
	ErrTooLarge       = errors.New("the file exceeds the size limit")
	ErrBusy           = errors.New("too many downloads are running")
)

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fec0::/10"),
}

type Link struct {
	target *url.URL
}

func (l Link) String() string { return l.target.String() }

func ParseLink(raw string) (Link, error) {
	if len(raw) > maxLinkBytes {
		return Link{}, fmt.Errorf("%w: too long", ErrBadLink)
	}
	trimmed := strings.TrimSpace(raw)
	for _, r := range trimmed {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return Link{}, fmt.Errorf("%w: contains spaces or control characters", ErrBadLink)
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return Link{}, fmt.Errorf("%w: unreadable", ErrBadLink)
	}
	parsed.Fragment, parsed.RawFragment = "", ""
	if err := permitted(parsed); err != nil {
		return Link{}, fmt.Errorf("%w: %w", ErrBadLink, err)
	}
	return Link{target: parsed}, nil
}

func permitted(target *url.URL) error {
	if target.Scheme != "https" || target.Opaque != "" {
		return errors.New("only https links are read")
	}
	if target.User != nil {
		return errors.New("links with a user name or password are not read")
	}
	host := target.Hostname()
	if host == "" || len(host) > maxHostBytes || strings.HasSuffix(target.Host, ":") {
		return errors.New("missing or overlong host")
	}
	if port := target.Port(); port != "" && port != strconv.Itoa(httpsPort) {
		return fmt.Errorf("only port %d is read", httpsPort)
	}
	if addr, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		if err := PublicHTTPS(netip.AddrPortFrom(addr, httpsPort)); err != nil {
			return err
		}
	}
	return nil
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
	MaxBytes int64
	Timeout  time.Duration
	Dial     func(ctx context.Context, network, address string) (net.Conn, error)
	TLS      *tls.Config

	slots  chan struct{}
	client *http.Client
}

func New(maxBytes int64, timeout time.Duration, concurrent int) *Fetcher {
	return (&Fetcher{MaxBytes: maxBytes, Timeout: timeout}).Ready(concurrent)
}

func guardedDialer() *net.Dialer {
	return &net.Dialer{
		Timeout: connectTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			peer, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrPrivateAddress, address)
			}
			return PublicHTTPS(peer)
		},
	}
}

func (f *Fetcher) Ready(concurrent int) *Fetcher {
	dial := f.Dial
	if dial == nil {
		dial = guardedDialer().DialContext
	}
	f.slots = make(chan struct{}, concurrent)
	f.client = &http.Client{
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            dial,
			TLSClientConfig:        f.TLS,
			TLSHandshakeTimeout:    handshakeTimeout,
			ResponseHeaderTimeout:  headerTimeout,
			MaxResponseHeaderBytes: maxHeaderBytes,
			DisableKeepAlives:      true,
			DisableCompression:     true,
		},
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("%w: too many redirects", ErrUnavailable)
			}
			if err := permitted(next.URL); err != nil {
				return fmt.Errorf("%w: %w", ErrForbiddenHost, err)
			}
			return nil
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

func withoutURL(err error) error {
	var wrapped *url.Error
	if errors.As(err, &wrapped) {
		return wrapped.Err
	}
	return err
}

func (f *Fetcher) Open(ctx context.Context, link Link) (*Download, error) {
	if link.target == nil {
		return nil, fmt.Errorf("%w: empty", ErrBadLink)
	}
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
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, link.target.String(), http.NoBody)
	if err != nil {
		release()
		return nil, fmt.Errorf("%w: %w", ErrBadLink, withoutURL(err))
	}
	request.Header.Set("User-Agent", agent)
	request.Header.Set("Accept", "*/*")
	response, err := f.client.Do(request)
	if err != nil {
		release()
		err = withoutURL(err)
		if errors.Is(err, ErrForbiddenHost) || errors.Is(err, ErrPrivateAddress) || errors.Is(err, ErrUnavailable) {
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
	name := filename(response.Header.Get(dispositionHeader), response.Request.URL, link.target)
	return &Download{Filename: name, Size: response.ContentLength, body: response.Body, release: release}, nil
}

func filename(disposition string, final, original *url.URL) string {
	if _, params, err := mime.ParseMediaType(disposition); err == nil {
		if name := plainName(params["filename"]); name != "" {
			return name
		}
	}
	for _, candidate := range []*url.URL{final, original} {
		if candidate == nil {
			continue
		}
		if name := plainName(path.Base(candidate.Path)); name != "" {
			return name
		}
	}
	return fallbackFilename
}

func plainName(value string) string {
	value = strings.TrimSpace(value[strings.LastIndexAny(value, `/\`)+1:])
	if value == "" || value == "." || value == ".." || len(value) > maxFilenameBytes {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ""
		}
	}
	return value
}
