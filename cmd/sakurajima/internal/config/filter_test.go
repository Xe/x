package config

import (
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeFilter(t *testing.T) {
	for _, tt := range []struct {
		name, body               string
		want                     Filter
		summary, subject, detail string
	}{
		{
			name: "valid CEL",
			body: `expression = "true"`,
			want: Filter{Name: "example", Expression: "true"},
		},
		{
			name:    "missing expression",
			summary: "Missing required argument",
			detail:  "expression",
		},
		{
			name:    "invalid type skips compilation",
			body:    "expression = []",
			summary: "Unsuitable value type",
			subject: "[",
		},
		{
			name:    "invalid CEL",
			body:    `expression = "taco"`,
			summary: "Invalid log filter expression",
			subject: `"taco"`,
			detail:  "undeclared reference",
		},
		{
			name: "unknown attribute",
			body: `expression = "true"
enabled = true`,
			summary: "Unsupported argument",
			subject: "enabled",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filename := t.Name() + "/filter.hcl"
			src := []byte("filter \"example\" {\n" + tt.body + "\n}")
			file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}
			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{{Type: "filter", LabelNames: []string{"name"}}},
			})
			if diags.HasErrors() || len(content.Blocks) != 1 {
				t.Fatalf("expected one filter block, got %d: %v", len(content.Blocks), diags)
			}
			block := content.Blocks[0]
			got, diags := decodeFilter(block)
			if tt.summary == "" {
				if len(diags) != 0 || got != tt.want {
					t.Fatalf("got %+v with diagnostics %v, want %+v", got, diags, tt.want)
				}
				return
			}
			if len(diags) != 1 {
				t.Fatalf("expected one diagnostic, got %d: %v", len(diags), diags)
			}
			d := diags[0]
			if d.Severity != hcl.DiagError || d.Summary != tt.summary || !strings.Contains(d.Detail, tt.detail) {
				t.Errorf("got %v, want error %q containing %q", d, tt.summary, tt.detail)
			}
			if d.Subject == nil || d.Subject.Filename != filename {
				t.Fatalf("expected subject in %s, got %v", filename, d.Subject)
			}
			if tt.subject == "" && *d.Subject != block.Body.MissingItemRange() {
				t.Errorf("expected body insertion point, got %v", d.Subject)
			}
			if subject := string(d.Subject.SliceBytes(src)); subject != tt.subject {
				t.Errorf("subject = %q, want %q", subject, tt.subject)
			}
		})
	}
}
