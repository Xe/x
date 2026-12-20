package entrypoint

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"

	"within.website/x/cmd/sakurajima/internal/config"
)

func newH2CReverseProxy(target *url.URL, d config.Domain) (*httputil.ReverseProxy, error) {
	if target == nil {
		return nil, fmt.Errorf("h2c target cannot be nil")
	}
	if target.Host == "" {
		return nil, fmt.Errorf("h2c target must have a host")
	}
	if target.Scheme != "http" && target.Scheme != "h2c" {
		return nil, fmt.Errorf("h2c target must use http:// or h2c:// scheme, got: %s", target.Scheme)
	}

	upstream := *target
	upstream.Scheme = "http"
	transport := newTransport(d, nil)
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetUnencryptedHTTP2(true)
	return &httputil.ReverseProxy{
		Rewrite:   rewriteTarget(&upstream, false),
		Transport: transport,
	}, nil
}
