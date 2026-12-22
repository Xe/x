package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeLogging(t *testing.T) {
	const access = "access_log = \"/var/log/access.log\"\n"
	type diagnostic struct {
		summary, subject, detail string
	}
	for _, tt := range []struct {
		name  string
		body  string
		want  Logging
		diags []diagnostic
	}{
		{
			name: "rotation and ordered filters",
			body: access + `max_size_mb = 100
max_age_days = 30
max_backups = 5
compress = true
filter "first" { expression = "true" }
filter "second" { expression = "false" }`,
			want: Logging{
				AccessLog: "/var/log/access.log", MaxSizeMB: 100, MaxAgeDays: 30, MaxBackups: 5, Compress: true,
				Filters: []Filter{{Name: "first", Expression: "true"}, {Name: "second", Expression: "false"}},
			},
		},
		{
			name: "zero values",
			body: access + `max_size_mb = 0
max_age_days = 0
max_backups = 0
compress = false`,
			want: Logging{AccessLog: "/var/log/access.log"},
		},
		{
			name: "maximum size",
			body: access + "max_size_mb = 512",
			want: Logging{AccessLog: "/var/log/access.log", MaxSizeMB: 512},
		},
		{
			name: "negative values",
			body: access + `max_backups = -3
max_age_days = -2
max_size_mb = -1`,
			diags: []diagnostic{
				{"Invalid log rotation setting", "-1", "max_size_mb"},
				{"Invalid log rotation setting", "-2", "max_age_days"},
				{"Invalid log rotation setting", "-3", "max_backups"},
			},
		},
		{
			name: "oversized logs and invalid CEL",
			body: access + `max_size_mb = 513
filter "bad" { expression = "taco" }
filter "also-bad" { expression = "burrito" }`,
			diags: []diagnostic{
				{"Invalid log rotation setting", "513", "512"},
				{"Invalid log filter expression", `"taco"`, "undeclared reference"},
				{"Invalid log filter expression", `"burrito"`, "undeclared reference"},
			},
		},
		{
			name: "type errors skip dependent checks",
			body: access + `max_age_days = true
filter "bad" { expression = [] }`,
			diags: []diagnostic{{"Unsuitable value type", "true", ""}, {"Unsuitable value type", "[", ""}},
		},
		{
			name:  "missing access log",
			diags: []diagnostic{{"Missing required argument", "", "access_log"}},
		},
		{
			name:  "unknown attribute",
			body:  access + "rotate = true",
			diags: []diagnostic{{"Unsupported argument", "rotate", ""}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filename := t.Name() + "/logging.hcl"
			src := []byte("logging {\n" + tt.body + "\n}")
			file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}
			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{{Type: "logging"}},
			})
			if diags.HasErrors() || len(content.Blocks) != 1 {
				t.Fatalf("expected one logging block, got %d: %v", len(content.Blocks), diags)
			}
			got, diags := decodeLogging(content.Blocks[0])
			if len(diags) != len(tt.diags) {
				t.Fatalf("got %d diagnostics, want %d: %v", len(diags), len(tt.diags), diags)
			}
			for i, want := range tt.diags {
				d := diags[i]
				if d.Severity != hcl.DiagError || d.Summary != want.summary || !strings.Contains(d.Detail, want.detail) {
					t.Errorf("diagnostic %d: got %v, want error %q containing %q", i, d, want.summary, want.detail)
				}
				if d.Subject == nil || d.Subject.Filename != filename {
					t.Fatalf("diagnostic %d: expected subject in %s, got %v", i, filename, d.Subject)
				}
				if subject := string(d.Subject.SliceBytes(src)); subject != want.subject {
					t.Errorf("diagnostic %d: subject = %q, want %q", i, subject, want.subject)
				}
			}
			if len(diags) == 0 && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
