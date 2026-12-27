package rpc

import (
	"net/http"
	"net/http/httputil"
	"net/url"
)

// NewProxy creates a reverse proxy forwarding /transmission/rpc requests to transmission-daemon.
func NewProxy(targetURL string) (http.Handler, error) {
	u, err := url.Parse(targetURL)
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(u)
	return proxy, nil
}
