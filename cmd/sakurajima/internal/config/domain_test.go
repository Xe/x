package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestDecodeDomain(t *testing.T) {
	const (
		host     = "anubis.techaro.lol"
		target   = "http://localhost:3000"
		health   = "http://localhost:9091/healthz"
		upstream = `target = "` + target + "\"\n"
		check    = `health_target = "` + health + "\"\n"
		auto     = "tls { autocert = true }\n"
		skip     = "insecure_skip_verify = true"
		basic    = upstream + check + auto
		badPair  = `cert = "./testdata/tls/invalid.crt"
key = "./testdata/tls/invalid.key"`
	)
	base := Domain{Name: host, Target: target, HealthTarget: health, TLS: TLS{Autocert: true}}
	manual := base
	manual.TLS = TLS{Cert: "./testdata/tls/selfsigned.crt", Key: "./testdata/tls/selfsigned.key"}
	https := base
	https.Target = "https://localhost:3000"
	https.InsecureSkipVerify = true
	socket := base
	socket.Target = "unix:///var/run/app.sock"
	full := base
	full.Name = "xn--bcher-kva.example"
	full.Timeouts = &Timeouts{Dial: time.Second, ResponseHeader: 10 * time.Second, Idle: 90 * time.Second}
	full.Limits = &Limits{MaxRequestBody: 10 << 20, MaxHeaderSize: 1 << 20, MaxHeaderCount: 42}

	type diagnostic struct {
		summary, subject string
	}
	for _, tt := range []struct {
		name  string
		label string
		body  string
		want  Domain
		diags []diagnostic
	}{
		{
			name: "manual certificate",
			body: upstream + check + `tls {
				cert = "./testdata/tls/selfsigned.crt"
				key = "./testdata/tls/selfsigned.key"
			}`,
			want: manual,
		},
		{name: "omitted optional blocks", body: basic, want: base},
		{
			name:  "normalized label and optional blocks",
			label: `"B\u00fccher.Example."`,
			body: basic + `timeouts { dial = "1s" }
limits { max_header_count = 42 }`,
			want: full,
		},
		{
			name:  "invalid domain name",
			label: `"\uFFFD.techaro.lol"`, body: basic,
			diags: []diagnostic{{InvalidDomainName, `"\uFFFD.techaro.lol"`}},
		},
		{name: "empty domain name", label: `""`, body: basic, diags: []diagnostic{{InvalidDomainName, `""`}}},
		{
			name:  "invalid TLS pair",
			body:  upstream + check + "tls {\n" + badPair + "\n}",
			diags: []diagnostic{{InvalidTLSKeypair, badPair}},
		},
		{
			name: "malformed URLs skip verification check",
			body: auto + `target = "file://[::1:3000"
health_target = "file://[::1:9091/healthz"
insecure_skip_verify = true`,
			diags: []diagnostic{{InvalidURL, `"file://[::1:3000"`}, {InvalidURL, `"file://[::1:9091/healthz"`}},
		},
		{
			name: "unsupported URL schemes",
			body: auto + `target = "file://localhost:3000"
health_target = "file://localhost:9091/healthz"`,
			diags: []diagnostic{{InvalidURL, `"file://localhost:3000"`}, {InvalidURL, `"file://localhost:9091/healthz"`}},
		},
		{
			name: "HTTPS allows insecure_skip_verify",
			body: check + auto + `target = "https://localhost:3000"
insecure_skip_verify = true`,
			want: https,
		},
		{name: "HTTP rejects insecure_skip_verify", body: basic + skip, diags: []diagnostic{{InvalidTLSVerification, skip}}},
		{
			name: "h2c rejects insecure_skip_verify",
			body: check + auto + `target = "h2c://localhost:3000"
insecure_skip_verify = true`,
			diags: []diagnostic{{InvalidTLSVerification, skip}},
		},
		{
			name: "unix rejects insecure_skip_verify",
			body: check + auto + `target = "unix://.sock"
insecure_skip_verify = true`,
			diags: []diagnostic{{InvalidTLSVerification, skip}},
		},
		{
			name:  "unix socket traversal",
			body:  check + auto + `target = "unix://../../../etc/passwd"`,
			diags: []diagnostic{{InvalidURL, `"unix://../../../etc/passwd"`}},
		},
		{
			name:  "empty socket path",
			body:  check + auto + `target = "unix://"`,
			diags: []diagnostic{{InvalidURL, `"unix://"`}},
		},
		{name: "valid socket", body: check + auto + `target = "unix:///var/run/app.sock"`, want: socket},
		{name: "missing target", body: check + auto + skip, diags: []diagnostic{{"Missing required argument", ""}}},
		{name: "missing health target", body: upstream + auto, diags: []diagnostic{{"Missing required argument", ""}}},
		{name: "missing TLS", body: upstream + check, diags: []diagnostic{{InvalidMissingTLSBlock, ""}}},
		{name: "duplicate TLS", body: basic + auto, diags: []diagnostic{{"Duplicate tls block", "tls"}}},
		{name: "duplicate limits", body: basic + "limits {}\nlimits {}", diags: []diagnostic{{"Duplicate limits block", "limits"}}},
		{name: "duplicate timeouts", body: basic + "timeouts {}\ntimeouts {}", diags: []diagnostic{{"Duplicate timeouts block", "timeouts"}}},
		{
			name: "independent child errors",
			body: basic + `limits { max_header_count = -1 }
timeouts { idle = "0s" }`,
			diags: []diagnostic{{InvalidMaxHeaderCount, "-1"}, {InvalidDuration, `"0s"`}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			label := tt.label
			if label == "" {
				label = `"` + host + `"`
			}
			filename := t.Name() + "/domain.hcl"
			src := "domain " + label + " {\n" + tt.body + "\n}"
			file, diags := hclsyntax.ParseConfig([]byte(src), filename, hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}
			content, diags := file.Body.Content(&hcl.BodySchema{
				Blocks: []hcl.BlockHeaderSchema{{Type: "domain", LabelNames: []string{"name"}}},
			})
			if diags.HasErrors() || len(content.Blocks) != 1 {
				t.Fatalf("expected one domain block, got %d: %v", len(content.Blocks), diags)
			}
			block := content.Blocks[0]
			var decoder snapshotDecoder
			got, diags := decoder.decodeDomain(block)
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
				if want.subject == "" {
					if *d.Subject != block.Body.MissingItemRange() {
						t.Errorf("expected body insertion point, got %v", d.Subject)
					}
					continue
				}
				// Duplicate blocks must point at the second occurrence.
				start := strings.LastIndex(src, want.subject)
				if start < 0 || d.Subject.Start.Byte != start || d.Subject.End.Byte != start+len(want.subject) {
					t.Errorf("diagnostic %d: got %v, want %q at byte %d", i, d.Subject, want.subject, start)
				}
			}
			if len(diags) == 0 && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMissingTargetHost(t *testing.T) {
	for _, target := range []string{"http://", "https://:443", "h2c:///path"} {
		t.Run(target, func(t *testing.T) {
			if !errors.Is(isURLValid(target), ErrInvalidURL) {
				t.Error("expected missing hostname error")
			}
		})
	}
}
