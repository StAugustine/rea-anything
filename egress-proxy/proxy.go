package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	dialTimeout   = 10 * time.Second
	headerTimeout = 10 * time.Second
	tunnelIdle    = 5 * time.Minute
)

type Proxy struct {
	allowed      map[string]struct{}
	allowPrivate bool
	resolver     *net.Resolver
	logger       *log.Logger
}

func NewProxy(targets []string, allowPrivate bool, logger *log.Logger) (*Proxy, error) {
	if len(targets) == 0 {
		return nil, errors.New("allowlist is empty")
	}
	allowed := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		host, port, err := net.SplitHostPort(strings.TrimSpace(target))
		if err != nil || host == "" || port == "" {
			return nil, fmt.Errorf("allowlist entry %q must be host:port", target)
		}
		allowed[net.JoinHostPort(strings.ToLower(host), port)] = struct{}{}
	}
	return &Proxy{allowed: allowed, allowPrivate: allowPrivate, resolver: net.DefaultResolver, logger: logger}, nil
}

func (p *Proxy) permitted(target string) bool {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return false
	}
	_, ok := p.allowed[net.JoinHostPort(strings.ToLower(host), port)]
	return ok
}

func public(ip net.IP) bool {
	blocked := ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast()
	return !blocked
}

func (p *Proxy) dial(ctx context.Context, target string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	addresses, err := p.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}
	dialer := &net.Dialer{Timeout: dialTimeout}
	lastErr := errors.New("no usable address")
	for _, address := range addresses {
		if !p.allowPrivate && !public(address.IP) {
			lastErr = fmt.Errorf("%s resolves to a non-public address", host)
			continue
		}
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

type idleConn struct {
	net.Conn
}

func (c idleConn) Read(buffer []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(tunnelIdle)); err != nil {
		return 0, err
	}
	return c.Conn.Read(buffer)
}

func splice(client, upstream net.Conn) {
	var group sync.WaitGroup
	pipe := func(dst, src net.Conn) {
		defer group.Done()
		_, _ = io.Copy(dst, idleConn{src})
		_ = dst.Close()
	}
	group.Add(2)
	go pipe(upstream, client)
	go pipe(client, upstream)
	group.Wait()
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		http.Error(w, "only CONNECT is supported", http.StatusMethodNotAllowed)
		return
	}
	if !p.permitted(r.Host) {
		p.logger.Printf("denied %s", r.Host)
		http.Error(w, "destination is not allowed", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dialTimeout)
	upstream, err := p.dial(ctx, r.Host)
	cancel()
	if err != nil {
		p.logger.Printf("unreachable %s: %v", r.Host, err)
		http.Error(w, "destination is unreachable", http.StatusBadGateway)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "tunnelling is not supported", http.StatusInternalServerError)
		_ = upstream.Close()
		return
	}
	client, _, err := hijacker.Hijack()
	if err != nil {
		p.logger.Printf("hijack: %v", err)
		_ = upstream.Close()
		return
	}
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	p.logger.Printf("tunnel %s", r.Host)
	splice(client, upstream)
}

func (p *Proxy) Server(addr string) *http.Server {
	return &http.Server{Addr: addr, Handler: p, ReadHeaderTimeout: headerTimeout}
}
