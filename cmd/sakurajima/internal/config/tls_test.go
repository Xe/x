package config

import (
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeTLS(t *testing.T) {
	const (
		cert    = `cert = "./testdata/tls/selfsigned.crt"`
		key     = `key = "./testdata/tls/selfsigned.key"`
		pair    = cert + "\n" + key
		auto    = "autocert = true"
		badPair = `key = "./testdata/tls/invalid.key"
cert = "./testdata/tls/invalid.crt"`
	)
	type diagnostic struct {
		summary, subject string
	}
	for _, tt := range []struct {
		name    string
		body    string
		want    TLS
		diags   []diagnostic
		missing string
	}{
		{
			name: "manual pair",
			body: pair + "\nautocert = false",
			want: TLS{Cert: "./testdata/tls/selfsigned.crt", Key: "./testdata/tls/selfsigned.key"},
		},
		{name: "automatic", body: auto, want: TLS{Autocert: true}},
		{name: "empty", diags: []diagnostic{{MissingTLSConfig, "tls"}}},
		{name: "disabled", body: "autocert = false", diags: []diagnostic{{MissingTLSConfig, "tls"}}},
		{name: "cert only", body: cert, missing: "key", diags: []diagnostic{{MissingTLSAttribute, ""}}},
		{name: "key only", body: key, missing: "cert", diags: []diagnostic{{MissingTLSAttribute, ""}}},
		{name: "automatic with cert", body: auto + "\n" + cert, diags: []diagnostic{{InvalidManualAndAutocert, auto}}},
		{name: "automatic with key", body: auto + "\n" + key, diags: []diagnostic{{InvalidManualAndAutocert, auto}}},
		{name: "automatic with pair", body: auto + "\n" + pair, diags: []diagnostic{{InvalidManualAndAutocert, auto}}},
		{name: "invalid pair in reverse order", body: badPair, diags: []diagnostic{{InvalidTLSKeypair, badPair}}},
		{
			name: "both paths missing",
			body: `cert = "./testdata/tls/nonexistent.crt"
key = "./testdata/tls/nonexistent.key"`,
			diags: []diagnostic{
				{InvalidFilename, `"./testdata/tls/nonexistent.crt"`},
				{InvalidFilename, `"./testdata/tls/nonexistent.key"`},
			},
		},
		{
			name:  "directory skips pair loading",
			body:  cert + "\n" + `key = "./testdata/tls"`,
			diags: []diagnostic{{InvalidFilename, `"./testdata/tls"`}},
		},
		{
			name:  "bad path type skips file checks",
			body:  "cert = []\n" + key,
			diags: []diagnostic{{"Unsuitable value type", "["}},
		},
		{
			name:  "bad autocert type skips mode checks",
			body:  "autocert = []",
			diags: []diagnostic{{"Unsuitable value type", "["}},
		},
		{
			name:  "unknown attribute",
			body:  auto + "\nother = true",
			diags: []diagnostic{{"Unsupported argument", "other"}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filename := t.Name() + "/tls.hcl"
			src := []byte("tls {\n" + tt.body + "\n}")
			file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}
			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{{Type: "tls"}},
			})
			if diags.HasErrors() || len(content.Blocks) != 1 {
				t.Fatalf("expected one TLS block, got %d: %v", len(content.Blocks), diags)
			}
			block := content.Blocks[0]
			var decoder snapshotDecoder
			got, diags := decoder.decodeTLS(block)
			if len(diags) != len(tt.diags) {
				t.Fatalf("got %d diagnostics, want %d: %v", len(diags), len(tt.diags), diags)
			}
			for i, want := range tt.diags {
				d := diags[i]
				if d.Severity != hcl.DiagError || d.Summary != want.summary {
					t.Errorf("diagnostic %d: got %v, want error %q", i, d, want.summary)
				}
				if d.Subject == nil || d.Subject.Filename != filename {
					t.Fatalf("diagnostic %d: expected subject in %s, got %v", i, filename, d.Subject)
				}
				if subject := string(d.Subject.SliceBytes(src)); subject != want.subject {
					t.Errorf("diagnostic %d: subject = %q, want %q", i, subject, want.subject)
				}
				if tt.missing != "" && (*d.Subject != block.Body.MissingItemRange() || !strings.Contains(d.Detail, `"`+tt.missing+`"`)) {
					t.Errorf("expected missing %q at body insertion point, got %v", tt.missing, d)
				}
			}
			if len(diags) == 0 && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
