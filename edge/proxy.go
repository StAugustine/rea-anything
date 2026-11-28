package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

const (
	apiPrefix       = "/api/"
	forwardedHeader = "X-Forwarded-For"
	headerTimeout   = 15 * time.Second
	idleTimeout     = 2 * time.Minute
	dialTimeout     = 10 * time.Second
	streamAtOnce    = -1
)

type Edge struct {
	api http.Handler
	web http.Handler
}

func upstream(target *url.URL) http.Handler {
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: dialTimeout}).DialContext,
		ResponseHeaderTimeout: 0,
		IdleConnTimeout:       idleTimeout,
		MaxIdleConnsPerHost:   16,
	}
	return &httputil.ReverseProxy{
		Transport:     transport,
		FlushInterval: streamAtOnce,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = r.In.Host
			r.Out.Header[forwardedHeader] = r.In.Header[forwardedHeader]
			r.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "upstream unavailable", http.StatusBadGateway)
		},
	}
}

func parseOrigin(name, raw string) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || (target.Path != "" && target.Path != "/") || target.RawQuery != "" {
		return nil, fmt.Errorf("%s must be an origin such as http://host:port, got %q", name, raw)
	}
	target.Path = ""
	return target, nil
}

func NewEdge(apiOrigin, webOrigin string) (*Edge, error) {
	api, err := parseOrigin("api", apiOrigin)
	if err != nil {
		return nil, err
	}
	web, err := parseOrigin("web", webOrigin)
	if err != nil {
		return nil, err
	}
	return &Edge{api: upstream(api), web: upstream(web)}, nil
}

func (e *Edge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, apiPrefix) {
		e.api.ServeHTTP(w, r)
		return
	}
	e.web.ServeHTTP(w, r)
}

func (e *Edge) Server(addr string) *http.Server {
	return &http.Server{Addr: addr, Handler: e, ReadHeaderTimeout: headerTimeout, IdleTimeout: idleTimeout}
}
