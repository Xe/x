package entrypoint

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"within.website/x/cmd/sakurajima/internal/config"
)

func TestServiceDiagnostics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service.hcl")
	src := `bind {
  http = "private-value"
  https = ":443"
  metrics = ":9090"
}
logging {
  access_log = "access.log"
  filter "redact" { expression = "private_value" }
}`
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	if _, err := loadServiceConfig(path, logger); !errors.Is(err, errInvalidConfig) {
		t.Fatalf("expected invalid config, got %v", err)
	}
	logs := buf.String()
	if strings.Contains(logs, "private") || strings.Count(logs, "\n") != 2 {
		t.Fatalf("expected two redacted diagnostics, got %s", logs)
	}
	for _, field := range []string{config.InvalidListener, "Invalid log filter expression", "service.hcl", `"line":2`, `"line":8`, `"column":10`, `"level":"ERROR"`} {
		if !strings.Contains(logs, field) {
			t.Errorf("missing %q in %s", field, logs)
		}
	}
}

func TestRuntimeSettings(t *testing.T) {
	d := config.Domain{}
	if got := domainTimeouts(d); got != config.DefaultTimeouts() {
		t.Fatalf("unexpected default timeouts: %+v", got)
	}
	d.Timeouts = &config.Timeouts{Dial: time.Second, ResponseHeader: 500 * time.Millisecond, Idle: time.Minute}
	tr := newTransport(d, nil)
	if tr.TLSHandshakeTimeout != time.Second || tr.ResponseHeaderTimeout != 500*time.Millisecond || tr.IdleConnTimeout != time.Minute {
		t.Fatal("transport ignored configured timeouts")
	}

	d.Limits = &config.Limits{MaxRequestBody: 3, MaxHeaderSize: 100, MaxHeaderCount: 1}
	h := WithLimits("example.org", GetDomainLimits(d), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), slog.New(slog.DiscardHandler))
	for _, tt := range []struct {
		name    string
		body    string
		headers http.Header
		status  int
	}{
		{"at limit", "abc", nil, http.StatusNoContent},
		{"oversized body", "abcd", nil, http.StatusRequestEntityTooLarge},
		{"oversized header", "", http.Header{"X-Test": {strings.Repeat("a", 100)}}, http.StatusRequestHeaderFieldsTooLarge},
		{"too many headers", "", http.Header{"X-A": {"a"}, "X-B": {"b"}}, http.StatusRequestHeaderFieldsTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			req.Header = tt.headers
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tt.status {
				t.Errorf("got %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestRouterRejectsInvalidAutocertSettings(t *testing.T) {
	cfg := createTestConfig(filepath.Join(t.TempDir(), "access.log"))
	cfg.Domains[0].TLS = config.TLS{Autocert: true}
	for _, tt := range []struct {
		name     string
		settings config.Autocert
	}{
		{"no storage", config.Autocert{}},
		{"two backends", config.Autocert{CacheDir: "/tmp/cache", S3Bucket: "bucket"}},
		{"relative directory", config.Autocert{CacheDir: "cache"}},
		{"local with prefix", config.Autocert{CacheDir: "/tmp/cache", S3Prefix: "prefix"}},
		{"bad redirect", config.Autocert{CacheDir: "/tmp/cache", HTTPRedirectCode: 400}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg.Autocert = &tt.settings
			if _, err := NewRouter(cfg, "INFO"); err == nil {
				t.Fatal("accepted invalid autocert settings")
			}
		})
	}
}
