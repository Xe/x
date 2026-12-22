package config

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeLimits(t *testing.T) {
	for _, tt := range []struct {
		name        string
		conf        string
		want        Limits
		wantSummary string
		wantSubject string
	}{
		{
			name: "empty",
			conf: `limits{}`,
			want: DefaultLimits(),
		},
		{
			name: "empty strings",
			conf: `limits{
				max_request_body = ""
				max_header_size = ""
				max_header_count = 100
			}`,
			want: Limits{
				MaxHeaderCount: DefaultMaxHeaderCount,
			},
			wantSummary: InvalidByteSize,
			wantSubject: `""`,
		},
		{
			name: "explicit zero header count",
			conf: `limits{
				max_header_count = 0
			}`,
			want: DefaultLimits(),
		},
		{
			name: "invalid strings",
			conf: `limits{
				max_request_body = "taco bell"
				max_header_size = "taco bell"
				max_header_count = 100
			}`,
			want: Limits{
				MaxHeaderCount: DefaultMaxHeaderCount,
			},
			wantSummary: InvalidByteSize,
			wantSubject: `"taco bell"`,
		},
		{
			name: "unknown attribute",
			conf: `limits{
				magic_missile = true
			}`,
			want:        DefaultLimits(),
			wantSummary: "Unsupported argument",
			wantSubject: `magic_missile`,
		},
		{
			name: "wrong type",
			conf: `limits{
				max_header_count = true
			}`,
			want:        DefaultLimits(),
			wantSummary: "Unsuitable value type",
			wantSubject: `true`,
		},
		{
			name: "sensible limits",
			conf: `limits{
				max_request_body = "512MB"
				max_header_size = "64KB"
				max_header_count = 100
			}`,
			want: Limits{
				MaxRequestBody: must(parseBytes("512MB")),
				MaxHeaderSize:  must(parseBytes("64KB")),
				MaxHeaderCount: 100,
			},
		},
		{
			name: "negative header count",
			conf: `limits {
				max_header_count = -1
			}`,
			want: Limits{
				MaxRequestBody: DefaultMaxRequestBody,
				MaxHeaderSize:  DefaultMaxHeaderSize,
				MaxHeaderCount: -1,
			},
			wantSummary: InvalidMaxHeaderCount,
			wantSubject: "-1",
		},
		{
			name: "invalid byte size",
			conf: `limits {
				max_header_size = "40XB"
			}`,
			want: Limits{
				MaxRequestBody: DefaultMaxRequestBody,
				MaxHeaderSize:  0,
				MaxHeaderCount: DefaultMaxHeaderCount,
			},
			wantSummary: InvalidByteSize,
			wantSubject: `"40XB"`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, diags := hclsyntax.ParseConfig([]byte(tt.conf), t.Name()+".hcl", hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}

			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{
					{Type: "limits"},
				},
			})
			if diags.HasErrors() {
				t.Fatal(diags)
			}

			result, diags := decodeLimits(content.Blocks[0])

			for _, d := range diags {
				if tt.wantSummary != d.Summary {
					t.Errorf("got summary %q, want %q", d.Summary, tt.wantSummary)
				}
				if got := string(d.Subject.SliceBytes([]byte(tt.conf))); got != tt.wantSubject {
					t.Errorf("subject = %q, want %q", got, tt.wantSubject)
				}
			}

			if !tt.want.Equals(result) {
				t.Error("result did not match what was expected")
				t.Logf("want:\n%v", tt.want.String())
				t.Logf("got:\n%v", result.String())
			}
		})
	}
}
