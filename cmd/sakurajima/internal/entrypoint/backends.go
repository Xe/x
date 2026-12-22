package entrypoint

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
	"within.website/x/cmd/sakurajima/internal/config"
)

// Keep per-domain failures separate from proxy readiness. One failed
// upstream must not remove unrelated domains from the load balancer.
type backendHealth struct {
	current atomic.Pointer[backendReport]
}

type backendReport struct {
	status int
	body   string
}

func (b *backendHealth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	report := b.current.Load()
	if report == nil {
		http.Error(w, "pending", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(report.status)
	fmt.Fprint(w, report.body)
}

func (b *backendHealth) run(ctx context.Context, rtr *Router) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		rtr.lock.RLock()
		domains := rtr.healthDomains
		rtr.lock.RUnlock()
		b.check(ctx, domains)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (b *backendHealth) check(ctx context.Context, domains []config.Domain) {
	var g errgroup.Group
	g.SetLimit(16)
	healthy := make([]bool, len(domains))
	for i, d := range domains {
		if ctx.Err() != nil {
			break
		}
		g.Go(func() error {
			healthy[i] = probeBackend(ctx, d)
			return nil
		})
	}
	g.Wait()

	var body strings.Builder
	status := http.StatusOK
	for i, d := range domains {
		result := "SERVING"
		if !healthy[i] {
			status = http.StatusServiceUnavailable
			result = "NOT_SERVING"
		}
		fmt.Fprintf(&body, "%s: %s\n", d.Name, result)
	}
	b.current.Store(&backendReport{status: status, body: body.String()})
}

func probeBackend(ctx context.Context, d config.Domain) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	u, err := url.Parse(d.HealthTarget)
	if err != nil {
		return false
	}

	var transport http.RoundTripper
	switch u.Scheme {
	case "http", "https":
		transport = newTransport(d, nil)
	case "h2c":
		proxy, err := newH2CReverseProxy(u, d)
		if err != nil {
			return false
		}
		u.Scheme = "http"
		transport = proxy.Transport
	case "unix":
		path := u.Path
		dialer := &net.Dialer{Timeout: domainTimeouts(d).Dial}
		transport = newTransport(d, func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", path)
		})
		u = &url.URL{Scheme: "http", Host: d.Name, Path: "/"}
	default:
		return false
	}
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
