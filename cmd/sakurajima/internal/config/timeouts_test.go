package config

import (
	"testing"
	"time"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeTimeouts(t *testing.T) {
	type diagnostic struct {
		summary string
		subject string
	}

	for _, tt := range []struct {
		name  string
		body  string
		want  Timeouts
		diags []diagnostic
	}{
		{
			name: "defaults",
			want: Timeouts{
				Dial:           5 * time.Second,
				ResponseHeader: 10 * time.Second,
				Idle:           90 * time.Second,
			},
		},
		{
			name: "partial override",
			body: `dial = "3s"`,
			want: Timeouts{
				Dial:           3 * time.Second,
				ResponseHeader: 10 * time.Second,
				Idle:           90 * time.Second,
			},
		},
		{
			name: "empty strings use defaults",
			body: `dial = ""
				response_header = ""
				idle = ""`,
			want: DefaultTimeouts(),
		},
		{
			name: "all overrides",
			body: `dial = "500ms"
				response_header = "1.5s"
				idle = "2m15s"`,
			want: Timeouts{
				Dial:           500 * time.Millisecond,
				ResponseHeader: 1500 * time.Millisecond,
				Idle:           135 * time.Second,
			},
		},
		{
			name: "non-positive durations",
			body: `response_header = "-1s"
				idle = "0s"`,
			diags: []diagnostic{
				{InvalidDuration, `"-1s"`},
				{InvalidDuration, `"0s"`},
			},
		},
		{
			name: "malformed durations in decoder order",
			body: `idle = "later"
				dial = "5"
				response_header = "10days"`,
			diags: []diagnostic{
				{InvalidDuration, `"5"`},
				{InvalidDuration, `"10days"`},
				{InvalidDuration, `"later"`},
			},
		},
		{
			name:  "type error does not cascade",
			body:  `dial = []`,
			diags: []diagnostic{{"Unsuitable value type", "["}},
		},
		{
			name:  "unknown attribute",
			body:  `connect = "1s"`,
			diags: []diagnostic{{"Unsupported argument", "connect"}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filename := t.Name() + "/timeouts.hcl"
			src := []byte("timeouts {\n" + tt.body + "\n}")
			file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}
			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{{Type: "timeouts"}},
			})
			if diags.HasErrors() || len(content.Blocks) != 1 {
				t.Fatalf("expected one timeouts block, got %d: %v", len(content.Blocks), diags)
			}

			got, diags := decodeTimeouts(content.Blocks[0])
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
			}
			if len(tt.diags) == 0 && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
