package entrypoint

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
)

var fingerprintHeaders = []string{"X-Http-Ja4h-Fingerprint", "X-Tls-Ja3n-Fingerprint", "X-Tls-Ja4-Fingerprint", "X-Tcp-Ja4t-Fingerprint"}

func stripClientHeaders(h http.Header) {
	for k := range h {
		name := strings.ToLower(k)
		if name == "forwarded" || name == "x-real-ip" || strings.HasPrefix(name, "x-forwarded-") || slices.Contains(fingerprintHeaders, http.CanonicalHeaderKey(k)) {
			delete(h, k)
		}
	}
}

// rewriteTarget runs after ReverseProxy removes hop-by-hop and standard
// forwarding headers. Only trust the direct peer and our computed fingerprints.
func rewriteTarget(target *url.URL, preserveHost bool) func(*httputil.ProxyRequest) {
	return func(p *httputil.ProxyRequest) {
		p.SetURL(target)
		if preserveHost {
			p.Out.Host = p.In.Host
		}
		h := p.Out.Header
		stripClientHeaders(h)
		stripClientHeaders(p.Out.Trailer)
		if ip, _, err := net.SplitHostPort(p.In.RemoteAddr); err == nil {
			h.Set("X-Real-IP", ip)
		}
		p.SetXForwarded()
		// A Connection header may have named a fingerprint for removal.
		for _, name := range fingerprintHeaders {
			if v := p.In.Header.Get(name); v != "" {
				h.Set(name, v)
			}
		}
	}
}
