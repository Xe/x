package entrypoint

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/acme/autocert"
)

func TestDomainDirectoryReload(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sakurajima.hcl")
	dir := filepath.Join(root, "sakurajima.d")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const base = `bind {
 http = ":80"
 https = ":443"
 metrics = "127.0.0.1:3036"
}
logging { access_log = "/dev/null" }
`
	const domain = `domain %q {
 target = "http://10.0.0.1"
 health_target = "http://127.0.0.1/healthz"
 tls { autocert = true }
}
`
	write(path, base)
	router := newRouter(t, loadConfig(t, path))
	router.opts.ConfigFname = path
	handler := router.httpHandler()
	check := func(host string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://"+host+":80/path?q=1", nil))
		if w.Code != status {
			t.Fatalf("%s: got %d, want %d", host, w.Code, status)
		}
		if status == 301 && w.Header().Get("Location") != "https://"+host+"/path?q=1" {
			t.Fatal(w.Header())
		}
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(dir, "a.hcl")
	b := filepath.Join(dir, "b.hcl")
	write(b, fmt.Sprintf(domain, "b.example.org"))
	write(a, fmt.Sprintf(domain, "A.example.org."))
	write(a+".bak", "ignored")
	if err := router.loadConfig(); !errors.Is(err, errInvalidConfig) {
		t.Fatalf("missing cache: %v", err)
	}
	main := base + fmt.Sprintf("autocert { cache_dir = %q }\n", filepath.Join(root, "cache"))
	write(path, main)
	check("a.example.org", 404)
	if err := router.loadConfig(); err != nil {
		t.Fatal(err)
	}
	if got := router.healthDomains; len(got) != 2 || got[0].Name != "a.example.org" {
		t.Fatalf("order: %v", got)
	}
	check("a.example.org", 301)
	check("unknown.example.org", 404)
	cache := router.autoMgr.Cache
	if _, ok := cache.(autocert.DirCache); !ok {
		t.Fatalf("cache %T", cache)
	}
	if err := cache.Put(t.Context(), "test", []byte("stored")); err != nil {
		t.Fatal(err)
	}
	restarted := newRouter(t, loadConfig(t, path))
	if data, err := restarted.autoMgr.Cache.Get(t.Context(), "test"); err != nil || string(data) != "stored" {
		t.Fatalf("read cache: %s %v", data, err)
	}
	for _, bad := range []string{"logging {}", "domain {", fmt.Sprintf(domain, "a.example.org")} {
		write(b, bad)
		if err := router.loadConfig(); err == nil {
			t.Fatalf("accepted %q", bad)
		}
		check("b.example.org", 301) // old route survives
	}
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	write(path, strings.Replace(main, ":80", ":81", 1))
	if err := router.loadConfig(); err == nil {
		t.Fatal("accepted listener change")
	}
	write(path, main)
	if err := router.loadConfig(); err != nil {
		t.Fatal(err)
	}
	check("b.example.org", 404)
	if _, err := router.GetCertificate(&tls.ClientHelloInfo{ServerName: "b.example.org"}); err != ErrNoCert {
		t.Fatal(err)
	}
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	if err := router.loadConfig(); err != nil {
		t.Fatal(err)
	}
	check("a.example.org", 404)
}
