package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
)

const mainConfig = `bind {
  http = ":80"
  https = ":443"
  metrics = ":9090"
}
logging { access_log = "access.log" }
`

const globalAuto = "autocert { cache_dir = \"/tmp/acme\" }\n"

func testDomain(host string) string {
	return fmt.Sprintf(`domain "%s" {
  target = "http://localhost:8080"
  health_target = "http://localhost:8080/health"
  tls { autocert = true }
}
`, host)
}

func writeConfig(t *testing.T, path, src string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "site.HCL")
	writeConfig(t, main, mainConfig+globalAuto+testDomain("FIRST.example."))
	fragments := filepath.Join(dir, "site.d")
	writeConfig(t, filepath.Join(fragments, "z.hcl"), testDomain("third.example"))
	writeConfig(t, filepath.Join(fragments, "a.hcl"), testDomain("second.example"))
	writeConfig(t, filepath.Join(fragments, "ignored.txt"), "bad")
	writeConfig(t, filepath.Join(fragments, "ignored.hcl", "nested.hcl"), "bad")
	r := Load(main)
	if len(r.Diagnostics) != 0 || len(r.Files) != 3 {
		t.Fatalf("got %d files, diagnostics %v", len(r.Files), r.Diagnostics)
	}
	if r.Config.Bind.HTTP != ":80" || r.Config.Logging.AccessLog != "access.log" || r.Config.Autocert == nil || r.Config.Autocert.CacheDir != "/tmp/acme" {
		t.Fatalf("unexpected globals: %+v", r.Config)
	}
	var names []string
	for _, domain := range r.Config.Domains {
		names = append(names, domain.Name)
	}
	if !reflect.DeepEqual(names, []string{"first.example", "second.example", "third.example"}) {
		t.Errorf("domain order: %v", names)
	}
}

func TestLoadJSON(t *testing.T) {
	main := filepath.Join(t.TempDir(), "site.JsOn")
	writeConfig(t, main, `{
		"bind": {"http": ":80", "https": ":443", "metrics": ":9090"},
		"logging": {"access_log": "access.log"}
	}`)
	r := Load(main)
	if len(r.Diagnostics) != 0 || r.Config.Bind.HTTPS != ":443" || r.Files[main] == nil {
		t.Fatalf("unexpected result: %+v", r)
	}
}

func TestLoadDiagnostics(t *testing.T) {
	type problem struct {
		file, summary, subject string
	}
	for _, tt := range []struct {
		name, main, a, b string
		want             []problem
	}{
		{
			name: "required blocks",
			want: []problem{{"site.hcl", "Missing bind block", ""}, {"site.hcl", "Missing logging block", ""}},
		},
		{
			name: "duplicate singletons",
			main: mainConfig + globalAuto + "bind {}\nlogging {}\nautocert {}",
			want: []problem{
				{"site.hcl", "Duplicate bind block", "bind"},
				{"site.hcl", "Duplicate logging block", "logging"},
				{"site.hcl", "Duplicate autocert block", "autocert"},
			},
		},
		{
			name: "normalized duplicates reference original",
			main: mainConfig + globalAuto + testDomain(`B\u00fccher.example.`),
			a:    testDomain("xn--bcher-kva.example"),
			b:    testDomain("XN--BCHER-KVA.EXAMPLE."),
			want: []problem{
				{"a.hcl", "Duplicate domain", `"xn--bcher-kva.example"`},
				{"b.hcl", "Duplicate domain", `"XN--BCHER-KVA.EXAMPLE."`},
			},
		},
		{
			name: "each autocert request",
			main: mainConfig + testDomain("main.example"),
			a:    testDomain("other.example"),
			want: []problem{
				{"site.hcl", "Missing global autocert block", "true"},
				{"a.hcl", "Missing global autocert block", "true"},
			},
		},
		{
			name: "invalid global is present",
			main: mainConfig + "autocert {}",
			a:    testDomain("example.org"),
			want: []problem{{"site.hcl", "Missing autocert storage", ""}},
		},
		{
			name: "global blocks forbidden in fragments",
			main: mainConfig,
			a:    globalAuto,
			b:    "bind {}",
			want: []problem{{"a.hcl", "Unsupported block type", "autocert"}, {"b.hcl", "Unsupported block type", "bind"}},
		},
		{
			name: "malformed domain header",
			main: mainConfig + "domain {}",
			want: []problem{{"site.hcl", "Missing name for domain", "{"}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			main := filepath.Join(dir, "site.hcl")
			writeConfig(t, main, tt.main)
			for name, src := range map[string]string{"a.hcl": tt.a, "b.hcl": tt.b} {
				if src != "" {
					writeConfig(t, filepath.Join(dir, "site.d", name), src)
				}
			}
			r := Load(main)
			if !reflect.DeepEqual(r.Config, Toplevel{}) || len(r.Diagnostics) != len(tt.want) {
				t.Fatalf("unexpected result: %+v", r)
			}
			for i, want := range tt.want {
				d := r.Diagnostics[i]
				if d.Severity != hcl.DiagError || d.Summary != want.summary || d.Subject == nil || filepath.Base(d.Subject.Filename) != want.file {
					t.Fatalf("diagnostic %d: got %v, want %+v", i, d, want)
				}
				src := r.Files[d.Subject.Filename].Bytes
				if got := string(d.Subject.SliceBytes(src)); got != want.subject {
					t.Errorf("diagnostic %d: highlighted %q, want %q", i, got, want.subject)
				}
				if strings.HasPrefix(d.Summary, "Duplicate ") && !strings.Contains(d.Detail, main+":") {
					t.Errorf("missing original location: %s", d.Detail)
				}
			}
		})
	}
}

func TestLoadFreshSnapshot(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "site.hcl")
	a := filepath.Join(dir, "site.d", "a.hcl")
	b := filepath.Join(dir, "site.d", "b.hcl")
	writeConfig(t, main, "bind {")
	writeConfig(t, a, "domain {")
	writeConfig(t, b, testDomain("example.org")+"logging {}")
	r := Load(main)
	if len(r.Diagnostics) != 3 || len(r.Files) != 3 {
		t.Fatalf("expected two syntax errors and one unsupported block: %+v", r)
	}
	for i, path := range []string{main, a, b} {
		if d := r.Diagnostics[i]; d.Subject == nil || d.Subject.Filename != path {
			t.Fatalf("diagnostic %d: got %v, want %s", i, d, path)
		}
	}
	writeConfig(t, main, mainConfig+globalAuto)
	writeConfig(t, a, "")
	writeConfig(t, b, testDomain("example.org"))
	fixed := Load(main)
	if fixed.Diagnostics.HasErrors() || len(fixed.Config.Domains) != 1 {
		t.Fatalf("corrected snapshot rejected: %+v", fixed)
	}
	var buf bytes.Buffer
	if err := r.WriteDiagnostics(&buf, false); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{main, a, b, "logging {}", "Unsupported block type"} {
		if !strings.Contains(buf.String(), text) {
			t.Errorf("missing %q in original diagnostics: %s", text, buf.String())
		}
	}
}

func TestLoadFileErrors(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "site.hcl")
	fragmentDir := filepath.Join(dir, "site.d")
	for _, tt := range []struct{ path, summary, detail string }{
		{main, "Failed to read file", main},
		{main + ".txt", "Unsupported configuration file format", main + ".txt"},
		{main, "Failed to read domain directory", fragmentDir},
	} {
		t.Run(tt.summary, func(t *testing.T) {
			if tt.detail == fragmentDir {
				writeConfig(t, main, mainConfig)
				writeConfig(t, fragmentDir, "not a directory")
			}
			r := Load(tt.path)
			if len(r.Diagnostics) != 1 || !r.Diagnostics.HasErrors() || r.Diagnostics[0].Summary != tt.summary || !strings.Contains(r.Diagnostics[0].Detail, tt.detail) {
				t.Fatalf("unexpected diagnostics: %v", r.Diagnostics)
			}
		})
	}
}

func TestMigrateJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "site.json")
	writeConfig(t, p, `{"bind":{"http":":80","https":":443","metrics":":9090"},"logging":{"access_log":"access.log"},"autocert":{"cache_dir":"/tmp/acme"},"domain":{"example.org":{"target":"http://localhost:8080","health_target":"http://localhost:8080/health","tls":{"autocert":true}}}}`)
	h := strings.TrimSuffix(p, ".json") + ".hcl"
	if d := Load(p).Diagnostics; d.HasErrors() {
		t.Fatal(d)
	}
	if _, e := os.Stat(h); !os.IsNotExist(e) {
		t.Fatal("check wrote file")
	}
	if d := LoadService(p).Diagnostics; d.HasErrors() {
		t.Fatal(d)
	}
	if _, e := os.Stat(h); e != nil {
		t.Fatal(e)
	}
	writeConfig(t, p, "broken")
	if d := LoadService(p).Diagnostics; d.HasErrors() {
		t.Fatal(d)
	}
}
