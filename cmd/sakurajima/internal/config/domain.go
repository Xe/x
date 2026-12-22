package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
	"golang.org/x/net/idna"
)

var (
	ErrInvalidDomainName      = errors.New("domain: name is invalid")
	ErrInvalidDomainTLSConfig = errors.New("domain: TLS config is invalid")
	ErrInvalidURL             = errors.New("invalid URL")
	ErrInvalidURLScheme       = errors.New("URL has invalid scheme")
	ErrInvalidTimeout         = errors.New("invalid timeout duration")

	InvalidDomainName      = "Invalid domain name"
	InvalidURL             = "Invalid URL"
	InvalidTLSVerification = "Invalid TLS verification setting"
	InvalidMissingTLSBlock = "Missing TLS block"
)

var domainSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "target", Required: true},
		{Name: "health_target", Required: true},
		{Name: "insecure_skip_verify"},
	},
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "tls"},
		{Type: "timeouts"},
		{Type: "limits"},
	},
}

func (s *snapshotDecoder) decodeDomain(block *hcl.Block) (Domain, hcl.Diagnostics) {
	var result Domain

	content, diags := block.Body.Content(domainSchema)

	name := block.Labels[0]
	nameRange := block.LabelRanges[0]

	host, err := idna.Lookup.ToASCII(name)
	host = strings.TrimSuffix(host, ".")

	if err != nil || host == "" {
		detail := "The domain name must be non-empty."
		if err != nil {
			detail = err.Error()
		}

		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  InvalidDomainName,
			Detail:   detail,
			Subject:  nameRange.Ptr(),
		})
	} else {
		result.Name = host
	}

	decodeURL := func(name string) (string, bool) {
		attr, ok := content.Attributes[name]
		if !ok {
			return "", false
		}

		var raw string
		d := gohcl.DecodeExpression(attr.Expr, nil, &raw)
		diags = append(diags, d...)

		if d.HasErrors() {
			return "", false
		}

		if err := isURLValid(raw); err != nil {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  InvalidURL,
				Detail:   fmt.Sprintf("Invalid %s: %v", name, err),
				Subject:  attr.Expr.Range().Ptr(),
				Context:  attr.Range.Ptr(),
			})
			return "", false
		}

		return raw, true
	}

	var targetOK bool
	result.Target, targetOK = decodeURL("target")
	result.HealthTarget, _ = decodeURL("health_target")

	if attr, ok := content.Attributes["insecure_skip_verify"]; ok {
		d := gohcl.DecodeExpression(attr.Expr, nil, &result.InsecureSkipVerify)
		diags = append(diags, d...)

		if !d.HasErrors() && targetOK && result.InsecureSkipVerify {
			u, err := url.Parse(result.Target)
			if err == nil && u.Scheme != "https" {
				diags = append(diags, &hcl.Diagnostic{
					Severity: hcl.DiagError,
					Summary:  InvalidTLSVerification,
					Detail:   "insecure_skip_verify requires an HTTPS target.",
					Subject:  attr.Range.Ptr(),
					Context:  hcl.RangeOver(content.Attributes["target"].Range, attr.Range).Ptr(),
				})
			}
		}
	}

	seen := make(singletons)
	for _, child := range content.Blocks {
		if !seen.accept(child, &diags) {
			continue
		}

		switch child.Type {
		case "tls":
			tlsConfig, d := s.decodeTLS(child)
			diags = append(diags, d...)
			result.TLS = tlsConfig

		case "timeouts":
			timeouts, d := decodeTimeouts(child)
			diags = append(diags, d...)
			result.Timeouts = &timeouts

		case "limits":
			limits, d := decodeLimits(child)
			diags = append(diags, d...)
			result.Limits = &limits
		}
	}

	if _, ok := seen["tls"]; !ok {
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  InvalidMissingTLSBlock,
			Detail:   "Each domain requires a tls block.",
			Subject:  block.Body.MissingItemRange().Ptr(),
		})
	}

	return result, diags
}

type Domain struct {
	Name               string
	TLS                TLS
	Target             string
	InsecureSkipVerify bool
	HealthTarget       string
	Timeouts           *Timeouts
	Limits             *Limits
}

func isURLValid(input string) error {
	u, err := url.Parse(input)
	if err != nil {
		return err
	}

	switch u.Scheme {
	case "http", "https", "h2c":
		if u.Hostname() == "" {
			return fmt.Errorf("%w: missing hostname", ErrInvalidURL)
		}
	case "unix":
		socketPath := strings.TrimPrefix(input, "unix://")
		if strings.Contains(socketPath, "../") {
			return fmt.Errorf("%w unix socket path contains path traversal: %s", ErrInvalidURLScheme, socketPath)
		}
		if socketPath == "" {
			return fmt.Errorf("%w unix socket path is empty", ErrInvalidURLScheme)
		}
	default:
		return fmt.Errorf("%w %s has scheme %s (want http, https, h2c, unix)", ErrInvalidURLScheme, input, u.Scheme)
	}

	return nil
}
