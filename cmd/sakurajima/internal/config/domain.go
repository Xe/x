package config

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

var (
	ErrInvalidDomainName      = errors.New("domain: name is invalid")
	ErrInvalidDomainTLSConfig = errors.New("domain: TLS config is invalid")
	ErrInvalidURL             = errors.New("invalid URL")
	ErrInvalidURLScheme       = errors.New("URL has invalid scheme")
	ErrInvalidTimeout         = errors.New("invalid timeout duration")
)

// Timeouts defines timeout durations for HTTP connections to a backend.
type Timeouts struct {
	Dial           string `hcl:"dial,optional"`
	ResponseHeader string `hcl:"response_header,optional"`
	Idle           string `hcl:"idle,optional"`
}

// DefaultTimeouts returns sensible default timeout values.
func DefaultTimeouts() Timeouts {
	return Timeouts{
		Dial:           "5s",
		ResponseHeader: "10s",
		Idle:           "90s",
	}
}

// Parse parses the human-readable timeout strings into time.Duration values.
func (t *Timeouts) Parse() (dial, responseHeader, idle time.Duration, err error) {
	def := DefaultTimeouts()
	if t == nil {
		t = &def
	}
	dial, err = time.ParseDuration(cmp.Or(t.Dial, def.Dial))
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid dial timeout: %w", err)
	}
	responseHeader, err = time.ParseDuration(cmp.Or(t.ResponseHeader, def.ResponseHeader))
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid response_header timeout: %w", err)
	}
	idle, err = time.ParseDuration(cmp.Or(t.Idle, def.Idle))
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid idle timeout: %w", err)
	}
	if dial <= 0 || responseHeader <= 0 || idle <= 0 {
		return 0, 0, 0, errors.New("timeouts must be positive")
	}
	return dial, responseHeader, idle, nil
}

type Domain struct {
	Name               string    `hcl:"name,label"`
	TLS                TLS       `hcl:"tls,block"`
	Target             string    `hcl:"target"`
	InsecureSkipVerify bool      `hcl:"insecure_skip_verify,optional"`
	HealthTarget       string    `hcl:"health_target"`
	Timeouts           *Timeouts `hcl:"timeouts,block"`
	Limits             *Limits   `hcl:"limits,block"`
}

func (d Domain) Valid() error {
	var errs []error

	if _, err := idna.Lookup.ToASCII(d.Name); err != nil {
		errs = append(errs, fmt.Errorf("%w %q: %w", ErrInvalidDomainName, d.Name, err))
	}

	if err := d.TLS.Valid(); err != nil {
		errs = append(errs, fmt.Errorf("%w: %w", ErrInvalidDomainTLSConfig, err))
	}

	if err := isURLValid(d.Target); err != nil {
		errs = append(errs, fmt.Errorf("target has %w %q: %w", ErrInvalidURL, d.Target, err))
	}

	if err := isURLValid(d.HealthTarget); err != nil {
		errs = append(errs, fmt.Errorf("health_target has %w %q: %w", ErrInvalidURL, d.HealthTarget, err))
	}

	// Validate InsecureSkipVerify is only used with HTTPS targets
	if d.InsecureSkipVerify {
		u, err := url.Parse(d.Target)
		if err == nil && u.Scheme != "https" {
			errs = append(errs, fmt.Errorf("insecure_skip_verify is only valid for https:// targets, got %s", u.Scheme))
		}
	}

	if d.Limits != nil {
		if err := d.Limits.Valid(); err != nil {
			errs = append(errs, fmt.Errorf("limits config is invalid: %w", err))
		}
	}

	if _, _, _, err := d.Timeouts.Parse(); err != nil {
		errs = append(errs, fmt.Errorf("%w: %w", ErrInvalidTimeout, err))
	}

	if len(errs) != 0 {
		return errors.Join(errs...)
	}

	return nil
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
