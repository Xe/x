package entrypoint

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/felixge/httpsnoop"
	"github.com/lum8rjack/go-ja4h"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
	"gopkg.in/natefinch/lumberjack.v2"
	"within.website/x/autocert/s3cache"
	"within.website/x/cmd/sakurajima/internal/config"
	"within.website/x/cmd/sakurajima/internal/logging"
	"within.website/x/cmd/sakurajima/internal/logging/expressions"
	"within.website/x/fingerprint"
)

var (
	ErrTargetInvalid     = errors.New("[unexpected] target invalid")
	ErrNoHandler         = errors.New("[unexpected] no handler for domain")
	ErrInvalidTLSKeypair = errors.New("[unexpected] invalid TLS keypair")
	ErrNoCert            = errors.New("this server does not have a certificate for that domain")

	requestsPerDomain = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "techaro",
		Subsystem: "sakurajima",
		Name:      "requests_total",
		Help:      "Completed requests for configured domains.",
	}, []string{"domain", "method", "response_code"})

	responseTime = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "techaro",
		Subsystem: "sakurajima",
		Name:      "request_duration_seconds",
		Help:      "Time spent handling requests for configured domains in seconds.",
	}, []string{"domain"})

	unresolvedRequests = promauto.NewCounter(prometheus.CounterOpts{
		Namespace: "techaro",
		Subsystem: "sakurajima",
		Name:      "unresolved_requests_total",
		Help:      "Requests with no configured domain.",
	})
)

// Bound the number of time series even when clients send arbitrary method names.
func metricMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}

type Router struct {
	autoSettings         config.Autocert
	healthDomains        []config.Domain
	bind                 config.Bind
	challenge            http.Handler
	lock                 sync.RWMutex
	routes               map[string]http.Handler
	tlsCerts             map[string]*tls.Certificate
	opts                 Options
	accessLog            atomic.Value // stores *lumberjack.Logger
	baseSlog             *slog.Logger
	log                  atomic.Value // stores *slog.Logger
	autoMgr              *autocert.Manager
	autocertRedirectCode int
}

func domainTimeouts(d config.Domain) config.Timeouts {
	if d.Timeouts == nil {
		return config.DefaultTimeouts()
	}
	return config.Timeouts{
		Dial:           cmp.Or(d.Timeouts.Dial, config.DefaultDialTimeout),
		ResponseHeader: cmp.Or(d.Timeouts.ResponseHeader, config.DefaultResponseHeaderTimeout),
		Idle:           cmp.Or(d.Timeouts.Idle, config.DefaultIdleTimeout),
	}
}

func newTransport(d config.Domain, dialContext func(context.Context, string, string) (net.Conn, error)) *http.Transport {
	timeouts := domainTimeouts(d)

	transport := &http.Transport{
		TLSHandshakeTimeout:   timeouts.Dial,
		ResponseHeaderTimeout: timeouts.ResponseHeader,
		IdleConnTimeout:       timeouts.Idle,
		MaxIdleConnsPerHost:   100,
	}

	// Set DialContext - use custom dialer if provided, otherwise create one with timeout
	if dialContext != nil {
		transport.DialContext = dialContext
	} else {
		dialer := &net.Dialer{Timeout: timeouts.Dial}
		transport.DialContext = dialer.DialContext
	}

	return transport
}

func (rtr *Router) setConfig(c config.Toplevel) error {
	var errs []error
	newMap := map[string]http.Handler{}
	newCerts := map[string]*tls.Certificate{}

	var filters []logging.LogFilter

	h := rtr.baseSlog.Handler()

	for _, f := range c.Logging.Filters {
		filter, err := expressions.NewFilter(rtr.baseSlog, f.Name, f.Expression)
		if err != nil {
			return fmt.Errorf("can't compile filter expression: %w", err)
		}

		filters = append(filters, filter.Filter)
	}

	if len(filters) != 0 {
		h = logging.NewFilteringHandler(h, filters...)
	}

	log := slog.New(h)

	var needsAutocert bool

	for _, d := range c.Domains {
		var domainErrs []error

		u, err := url.Parse(d.Target)
		if err != nil {
			domainErrs = append(domainErrs, fmt.Errorf("%w %q: %v", ErrTargetInvalid, d.Target, err))
		}

		var h http.Handler

		if u != nil {
			switch u.Scheme {
			case "http", "https":
				rp := &httputil.ReverseProxy{Rewrite: rewriteTarget(u, true)}
				transport := newTransport(d, nil)

				if d.InsecureSkipVerify {
					if u.Scheme != "https" {
						domainErrs = append(domainErrs, fmt.Errorf("insecure_skip_verify can only be used with https:// targets, got %s", u.Scheme))
					}
					slog.Warn("SECURITY WARNING: TLS certificate verification disabled",
						"domain", d.Name,
						"target", u.Host,
						"risk", "Man-in-the-Middle attacks possible")
					transport.TLSClientConfig = &tls.Config{
						InsecureSkipVerify: true,
					}
				}

				rp.Transport = transport
				h = rp
			case "h2c":
				h2cProxy, err := newH2CReverseProxy(u, d)
				if err != nil {
					domainErrs = append(domainErrs, fmt.Errorf("can't create h2c proxy: %w", err))
				} else {
					h = h2cProxy
				}
			case "unix":
				socketPath := strings.TrimPrefix(d.Target, "unix://")
				socketPath = filepath.Clean(socketPath)
				if !filepath.IsAbs(socketPath) {
					domainErrs = append(domainErrs, fmt.Errorf("unix socket path must be absolute: %s", socketPath))
					break
				}
				timeouts := domainTimeouts(d)
				dialer := &net.Dialer{Timeout: timeouts.Dial}
				dialContext := func(ctx context.Context, _, _ string) (net.Conn, error) {
					return dialer.DialContext(ctx, "unix", socketPath)
				}
				h = &httputil.ReverseProxy{
					Rewrite:   rewriteTarget(&url.URL{Scheme: "http", Host: d.Name}, false),
					Transport: newTransport(d, dialContext),
				}
			}
		}

		if h == nil {
			domainErrs = append(domainErrs, ErrNoHandler)
		}

		// Wrap handler with request size limits middleware
		limits := GetDomainLimits(d)
		h = WithLimits(d.Name, limits, h, log)

		newMap[d.Name] = h

		if d.TLS.Autocert {
			needsAutocert = true
		} else {
			cert, err := tls.LoadX509KeyPair(d.TLS.Cert, d.TLS.Key)
			if err != nil {
				domainErrs = append(domainErrs, fmt.Errorf("%w: %w", ErrInvalidTLSKeypair, err))
			}
			newCerts[d.Name] = &cert
		}

		if len(domainErrs) != 0 {
			errs = append(errs, fmt.Errorf("invalid domain %s: %w", d.Name, errors.Join(domainErrs...)))
		}
	}

	if len(errs) != 0 {
		return fmt.Errorf("can't compile config to routing map: %w", errors.Join(errs...))
	}

	// Initialize autocert manager if needed
	var autoMgr *autocert.Manager
	var challenge http.Handler
	var settings config.Autocert
	if needsAutocert {
		if c.Autocert == nil {
			return errors.New("missing autocert configuration")
		}
		settings = *c.Autocert
		// NewRouter also accepts configurations constructed directly in Go.
		if (settings.CacheDir == "") == (settings.S3Bucket == "") {
			return errors.New("autocert requires exactly one storage backend")
		}
		if settings.CacheDir != "" && (!filepath.IsAbs(settings.CacheDir) || settings.S3Prefix != "") {
			return errors.New("local autocert storage requires an absolute cache directory and no S3 prefix")
		}
		switch settings.HTTPRedirectCode {
		case 0, http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		default:
			return errors.New("invalid autocert redirect code")
		}
		settings.HTTPRedirectCode = 0 // A redirect change does not require a new ACME account.
		rtr.lock.RLock()
		if settings == rtr.autoSettings {
			autoMgr = rtr.autoMgr
		}
		rtr.lock.RUnlock()
		if autoMgr == nil {
			var cache autocert.Cache
			if settings.CacheDir != "" {
				cache = autocert.DirCache(settings.CacheDir)
			} else {
				var err error
				cache, err = s3cache.New(context.Background(), s3cache.Options{Bucket: c.Autocert.S3Bucket, Prefix: c.Autocert.S3Prefix})
				if err != nil {
					return fmt.Errorf("failed to init s3 autocert cache: %w", err)
				}
			}
			autoMgr = &autocert.Manager{
				Prompt:     autocert.AcceptTOS,
				HostPolicy: rtr.allowAutocert,
				Cache:      cache,
				Email:      c.Autocert.Email,
			}

			if c.Autocert.DirectoryURL != "" {
				autoMgr.Client = &acme.Client{DirectoryURL: c.Autocert.DirectoryURL}
			}
		}
		// Register HTTP-01 before exposing the manager to TLS handshakes.
		challenge = autoMgr.HTTPHandler(nil)
	}

	lum := &lumberjack.Logger{
		Filename:   c.Logging.AccessLog,
		MaxSize:    c.Logging.MaxSizeMB,
		MaxAge:     c.Logging.MaxAgeDays,
		MaxBackups: c.Logging.MaxBackups,
		Compress:   c.Logging.Compress,
	}

	rtr.lock.Lock()
	rtr.routes = newMap
	rtr.healthDomains = c.Domains
	rtr.bind = c.Bind
	rtr.tlsCerts = newCerts
	oldLog, _ := rtr.accessLog.Swap(lum).(*lumberjack.Logger)
	rtr.autoSettings = settings
	rtr.challenge = challenge
	rtr.log.Store(log)
	rtr.autoMgr = autoMgr
	if c.Autocert != nil && c.Autocert.HTTPRedirectCode != 0 {
		rtr.autocertRedirectCode = c.Autocert.HTTPRedirectCode
	} else {
		rtr.autocertRedirectCode = http.StatusMovedPermanently
	}
	rtr.lock.Unlock()
	if oldLog != nil {
		if err := oldLog.Close(); err != nil {
			log.Warn("close access log", "err", err)
		}
	}
	return nil
}

func (rtr *Router) allowAutocert(_ context.Context, host string) error {
	rtr.lock.RLock()
	defer rtr.lock.RUnlock()
	if rtr.routes[host] == nil || rtr.tlsCerts[host] != nil {
		return ErrNoCert
	}
	return nil
}

func (rtr *Router) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	rtr.lock.RLock()
	host := strings.TrimSuffix(strings.ToLower(hello.ServerName), ".")
	cert, ok := rtr.tlsCerts[host]
	_, configured := rtr.routes[host]
	auto := rtr.autoMgr
	rtr.lock.RUnlock()

	if ok {
		return cert, nil
	}

	if configured && auto != nil {
		// Delegate to autocert manager for configured hosts
		return auto.GetCertificate(hello)
	}

	return nil, ErrNoCert
}

func (rtr *Router) loadConfig() error {
	if logger := rtr.log.Load(); logger != nil {
		logger.(*slog.Logger).Info("reloading config", "fname", rtr.opts.ConfigFname)
	}
	cfg, err := loadServiceConfig(rtr.opts.ConfigFname, rtr.baseSlog)
	if err != nil {
		return err
	}
	rtr.lock.RLock()
	bind := rtr.bind
	rtr.lock.RUnlock()
	if cfg.Bind != bind {
		return errors.New("listener changes require a restart")
	}

	if err := rtr.setConfig(cfg); err != nil {
		return err
	}

	if logger := rtr.log.Load(); logger != nil {
		logger.(*slog.Logger).Info("done reloading config", "domains", len(cfg.Domains))
	}

	return nil
}

func (rtr *Router) backgroundReloadConfig(ctx context.Context, ch <-chan os.Signal) {

	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
			if err := rtr.loadConfig(); err != nil {
				slog.ErrorContext(ctx, "can't reload config", "fname", rtr.opts.ConfigFname, "err", err)
			}
		}
	}
}

func NewRouter(c config.Toplevel, logLevel string) (*Router, error) {
	baseLog := logging.InitSlog(logLevel)
	result := &Router{
		routes:   map[string]http.Handler{},
		baseSlog: baseLog,
	}
	result.accessLog.Store((*lumberjack.Logger)(nil))
	result.log.Store(baseLog)

	if err := result.setConfig(c); err != nil {
		return nil, err
	}

	return result, nil
}

func (rtr *Router) HandleHTTP(ctx context.Context, ln net.Listener) error {
	srv := http.Server{
		Handler: rtr.httpHandler(),
	}

	return serve(ctx, &srv, ln)
}

func requestHost(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func (rtr *Router) httpHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := requestHost(r.Host)
		rtr.lock.RLock()
		challenge, code := rtr.challenge, rtr.autocertRedirectCode
		_, configured := rtr.routes[host]
		rtr.lock.RUnlock()
		if challenge == nil {
			rtr.ServeHTTP(w, r)
			return
		}
		if !configured {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/.well-known/acme-challenge/") {
			challenge.ServeHTTP(w, r)
			return
		}
		u := *r.URL
		u.Scheme, u.Host = "https", host
		http.Redirect(w, r, u.String(), code)
	})
}

func (rtr *Router) HandleHTTPS(ctx context.Context, ln net.Listener) error {
	tc := &tls.Config{
		GetCertificate: rtr.GetCertificate,
	}

	srv := &http.Server{
		Handler:   rtr,
		TLSConfig: tc,
	}

	fingerprint.ApplyTLSFingerprinter(srv)
	return serve(ctx, srv, ln)
}

func (rtr *Router) handleMetrics(ctx context.Context, ln net.Listener) error {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/readyz", readyz)
	mux.HandleFunc("/healthz", healthz)
	backends := &backendHealth{}
	mux.Handle("/backends", backends)
	probeCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		backends.run(probeCtx, rtr)
	}()
	err := serve(ctx, &http.Server{Handler: mux}, ln)
	cancel()
	<-done
	return err
}

func (rtr *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := requestHost(r.Host)

	var h http.Handler
	var ok bool

	ja4hFP := ja4h.JA4H(r)
	stripClientHeaders(r.Header)

	if logger := rtr.log.Load(); logger != nil {
		logger.(*slog.Logger).DebugContext(r.Context(), "got request", "method", r.Method, "host", host, "path", r.URL.Path)
	}

	rtr.lock.RLock()
	h, ok = rtr.routes[host]
	rtr.lock.RUnlock()

	if !ok {
		unresolvedRequests.Inc()
		http.NotFound(w, r) // TODO(Xe): brand this
		return
	}

	r.Header.Set("X-Http-Ja4h-Fingerprint", ja4hFP)

	if fp := fingerprint.GetTLSFingerprint(r); fp != nil {
		if ja3n := fp.JA3N(); ja3n != nil {
			r.Header.Set("X-Tls-Ja3n-Fingerprint", ja3n.String())
		}
		if ja4 := fp.JA4(); ja4 != nil {
			r.Header.Set("X-Tls-Ja4-Fingerprint", ja4.String())
		}
	}

	if tcpFP := fingerprint.GetTCPFingerprint(r); tcpFP != nil {
		r.Header.Set("X-Tcp-Ja4t-Fingerprint", tcpFP.String())
	}

	m := httpsnoop.CaptureMetrics(h, w, r)

	requestsPerDomain.WithLabelValues(host, metricMethod(r.Method), fmt.Sprint(m.Code)).Inc()
	responseTime.WithLabelValues(host).Observe(m.Duration.Seconds())

	if logger := rtr.log.Load(); logger != nil {
		logger.(*slog.Logger).DebugContext(r.Context(), "request completed", "host", host, "method", r.Method, "response_code", m.Code, "duration_ms", m.Duration.Milliseconds())
	}

	// Finish writes before a reload retires the old log.
	rtr.lock.RLock()
	defer rtr.lock.RUnlock()
	if accessLog := rtr.accessLog.Load(); accessLog != nil {
		if logger, ok := accessLog.(*lumberjack.Logger); ok && logger != nil {
			logging.LogHTTPRequest(logger, r, m.Code, m.Written, m.Duration)
		}
	}
}
