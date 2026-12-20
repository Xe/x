package entrypoint

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"within.website/x/cmd/sakurajima/internal/config"
)

func TestServeDrainsActiveRequest(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	draining := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		select {
		case <-draining:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
			return
		}
	})}
	srv.RegisterOnShutdown(func() { close(draining) })
	done := make(chan error, 1)
	go func() { done <- serve(ctx, srv, ln) }()
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status: %v", resp.Status)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not drain")
	}
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatal("missing server deadline")
	}
}

func TestBackendHealth(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusNoContent)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	srv := httptest.NewServer(h)
	defer srv.Close()
	h2 := newH2cServer(t, h)
	var health backendHealth
	for _, tc := range []struct {
		name, target string
		want         int
	}{
		{"unhealthy", srv.URL, http.StatusServiceUnavailable},
		{"healthy", srv.URL + "/ok", http.StatusOK},
		{"redirect", srv.URL + "/redirect", http.StatusServiceUnavailable},
		{"h2c", "h2c" + strings.TrimPrefix(h2.URL, "http") + "/ok", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			health.check(t.Context(), []config.Domain{{Name: tc.name, HealthTarget: tc.target}})
			w := httptest.NewRecorder()
			health.ServeHTTP(w, httptest.NewRequest("GET", "/backends", nil))
			if w.Code != tc.want || !strings.HasPrefix(w.Body.String(), tc.name+": ") {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
		})
	}
}
