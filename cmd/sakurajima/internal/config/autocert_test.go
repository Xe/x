package config

import (
	"fmt"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeAutocert(t *testing.T) {
	const (
		local  = `cache_dir = "/var/lib/sakurajima/acme"`
		bucket = `s3_bucket = "bucket"`
		prefix = `s3_prefix = "test"`
	)
	type diagnostic struct {
		summary, subject string
	}
	type testCase struct {
		name  string
		body  string
		want  Autocert
		diags []diagnostic
	}
	cases := []testCase{
		{
			name: "local with default redirect",
			body: local,
			want: Autocert{CacheDir: "/var/lib/sakurajima/acme", HTTPRedirectCode: 301},
		},
		{
			name: "S3 and ACME settings",
			body: bucket + "\n" + prefix + `
email = "admin@example.org"
directory_url = "https://example.org/directory"
http_redirect_code = 0`,
			want: Autocert{
				S3Bucket: "bucket", S3Prefix: "test",
				Email: "admin@example.org", DirectoryURL: "https://example.org/directory",
				HTTPRedirectCode: 301,
			},
		},
		{name: "neither", diags: []diagnostic{{"Missing autocert storage", ""}}},
		{
			name:  "bucket after directory",
			body:  local + "\n" + bucket,
			diags: []diagnostic{{"Conflicting autocert storage", bucket}},
		},
		{
			name:  "directory after bucket",
			body:  bucket + "\n" + local,
			diags: []diagnostic{{"Conflicting autocert storage", local}},
		},
		{
			name: "independent validation errors",
			body: `cache_dir = "relative"
s3_prefix = "test"
http_redirect_code = 304`,
			diags: []diagnostic{
				{"Invalid cache directory", `"relative"`},
				{"Missing S3 bucket", prefix},
				{"Invalid HTTP redirect code", "304"},
			},
		},
		{
			name:  "invalid bucket skips dependent checks",
			body:  prefix + "\ns3_bucket = []",
			diags: []diagnostic{{"Unsuitable value type", "["}},
		},
		{
			name:  "invalid redirect type",
			body:  local + "\nhttp_redirect_code = true",
			diags: []diagnostic{{"Unsuitable value type", "true"}},
		},
		{
			name:  "unknown attribute",
			body:  local + "\nregion = \"auto\"",
			diags: []diagnostic{{"Unsupported argument", "region"}},
		},
	}
	for _, code := range []int{301, 302, 303, 307, 308} {
		cases = append(cases, testCase{
			name: fmt.Sprintf("redirect %d", code),
			body: fmt.Sprintf("%s\nhttp_redirect_code = %d", bucket, code),
			want: Autocert{S3Bucket: "bucket", HTTPRedirectCode: code},
		})
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			filename := t.Name() + "/autocert.hcl"
			src := []byte("autocert {\n" + tt.body + "\n}")
			file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}
			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{{Type: "autocert"}},
			})
			if diags.HasErrors() || len(content.Blocks) != 1 {
				t.Fatalf("expected one autocert block, got %d: %v", len(content.Blocks), diags)
			}
			block := content.Blocks[0]
			got, diags := decodeAutocert(block)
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
				if want.subject == "" && *d.Subject != block.Body.MissingItemRange() {
					t.Errorf("expected body insertion point, got %v", d.Subject)
				}
				if subject := string(d.Subject.SliceBytes(src)); subject != want.subject {
					t.Errorf("diagnostic %d: subject = %q, want %q", i, subject, want.subject)
				}
			}
			if len(diags) == 0 && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
