package config

import (
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeBind(t *testing.T) {
	const (
		http    = "http = \":8081\"\n"
		https   = "https = \":8082\"\n"
		metrics = "metrics = \":8083\"\n"
	)
	type diagnostic struct {
		summary, subject string
	}
	for _, tt := range []struct {
		name  string
		body  string
		want  Bind
		diags []diagnostic
	}{
		{
			name: "all interfaces",
			body: http + https + metrics,
			want: Bind{HTTP: ":8081", HTTPS: ":8082", Metrics: ":8083"},
		},
		{
			name: "hostname and IP addresses",
			body: `http = "localhost:80"
https = "[::1]:443"
metrics = "127.0.0.1:9090"`,
			want: Bind{HTTP: "localhost:80", HTTPS: "[::1]:443", Metrics: "127.0.0.1:9090"},
		},
		{
			name: "invalid listeners in schema order",
			body: `metrics = "localhost"
https = "::1:443"
http = ""`,
			diags: []diagnostic{
				{InvalidListener, `""`},
				{InvalidListener, `"::1:443"`},
				{InvalidListener, `"localhost"`},
			},
		},
		{
			name:  "type error skips address validation",
			body:  http + "https = []\n" + metrics,
			diags: []diagnostic{{"Unsuitable value type", "["}},
		},
		{
			name:  "unknown listener",
			body:  http + https + metrics + `admin = ":9091"`,
			diags: []diagnostic{{"Unsupported argument", "admin"}},
		},
		{
			name: "all listeners required",
			diags: []diagnostic{
				{"Missing required argument", "http"},
				{"Missing required argument", "https"},
				{"Missing required argument", "metrics"},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filename := t.Name() + "/bind.hcl"
			src := []byte("bind {\n" + tt.body + "\n}")
			file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}
			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{{Type: "bind"}},
			})
			if diags.HasErrors() || len(content.Blocks) != 1 {
				t.Fatalf("expected one bind block, got %d: %v", len(content.Blocks), diags)
			}
			block := content.Blocks[0]
			got, diags := decodeBind(block)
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
				if want.summary == "Missing required argument" {
					if *d.Subject != block.Body.MissingItemRange() || !strings.Contains(d.Detail, `"`+want.subject+`"`) {
						t.Errorf("expected missing %q at body insertion point, got %v", want.subject, d)
					}
				} else if subject := string(d.Subject.SliceBytes(src)); subject != want.subject {
					t.Errorf("diagnostic %d: subject = %q, want %q", i, subject, want.subject)
				}
			}
			if len(diags) == 0 && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
