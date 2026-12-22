package entrypoint

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"within.website/x/cmd/sakurajima/internal/config"
)

func TestProxyForwarding(t *testing.T) {
	for _, scheme := range []string{"http", "https", "h2c", "unix"} {
		t.Run(scheme, func(t *testing.T) {
			cfg := loadConfig(t, "./testdata/good/selfsigned.hcl")
			cfg.Logging.AccessLog = filepath.Join(t.TempDir(), "access.log")
			d := &cfg.Domains[0]
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					t.Error(err)
				}
				if len(r.Trailer) > 0 {
					t.Errorf("unexpected trailers: %v", r.Trailer)
				}
				for k, want := range map[string]string{"Forwarded": "", "X-Forwarded-For": "192.0.2.1", "X-Forwarded-Host": d.Name, "X-Forwarded-Proto": "https", "X-Forwarded-Port": "", "X-Real-IP": "192.0.2.1", "X-Tls-Ja4-Fingerprint": ""} {
					if got := strings.Join(r.Header.Values(k), ","); got != want {
						t.Errorf("%s = %q, want %q", k, got, want)
					}
				}
				if got := r.Header.Get("X-Http-Ja4h-Fingerprint"); got == "" || got == "bogus" {
					t.Errorf("bad computed fingerprint %q", got)
				}
			})
			switch scheme {
			case "http":
				srv := httptest.NewServer(handler)
				defer srv.Close()
				d.Target = srv.URL
			case "https":
				srv := httptest.NewTLSServer(handler)
				defer srv.Close()
				d.Target = srv.URL
				d.InsecureSkipVerify = true
			case "h2c":
				srv := newH2cServer(t, handler)
				d.Target = "h2c" + strings.TrimPrefix(srv.URL, "http")
			case "unix":
				path := filepath.Join(t.TempDir(), "app.sock")
				ln, err := net.Listen("unix", path)
				if err != nil {
					t.Fatal(err)
				}
				srv := &http.Server{Handler: handler}
				defer srv.Close()
				go srv.Serve(ln)
				d.Target = "unix://" + path
			}
			proxy := newRouter(t, cfg)
			req := httptest.NewRequest("POST", "https://"+d.Name+"/", strings.NewReader("body"))
			req.ContentLength = -1
			req.Trailer = http.Header{"X-Forwarded-For": {"bogus"}, "X-Real-IP": {"bogus"}}
			for _, k := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Real-IP", "X-Http-Ja4h-Fingerprint", "X-Tls-Ja4-Fingerprint"} {
				req.Header.Set(k, "bogus")
			}
			req.Header.Set("Connection", "X-Http-Ja4h-Fingerprint, X-Forwarded-For, X-Real-IP")
			rec := httptest.NewRecorder()
			proxy.ServeHTTP(rec, req)
			if rec.Code != 200 {
				t.Fatal(rec.Code)
			}
		})
	}
}

func TestH2CHeaderTimeout(t *testing.T) {
	srv := newH2cServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	rp, err := newH2CReverseProxy(mustParseURL(srv.URL), config.Domain{Timeouts: &config.Timeouts{ResponseHeader: 100 * time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: rp.Transport}
	defer client.CloseIdleConnections()
	resp, err := client.Get(srv.URL)
	if resp != nil {
		resp.Body.Close()
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("expected header timeout, got %v", err)
	}
}
