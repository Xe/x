package entrypoint

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"within.website/x/cmd/sakurajima/internal"
	"within.website/x/cmd/sakurajima/internal/config"
)

type Options struct {
	ConfigFname string
	LogLevel    string
}

func Main(ctx context.Context, opts Options) error {
	internal.SetHealth("sakurajima", healthv1.HealthCheckResponse_NOT_SERVING)

	cfg, err := config.Load(opts.ConfigFname)
	if err != nil {
		return err
	}

	rtr, err := NewRouter(cfg, opts.LogLevel)
	if err != nil {
		return err
	}
	rtr.opts = opts
	// Bind all listeners before exposing readiness or starting any servers.
	httpLn, err := net.Listen("tcp", cfg.Bind.HTTP)
	if err != nil {
		return fmt.Errorf("HTTP: %w", err)
	}
	defer httpLn.Close()
	httpsLn, err := net.Listen("tcp", cfg.Bind.HTTPS)
	if err != nil {
		return fmt.Errorf("HTTPS: %w", err)
	}
	defer httpsLn.Close()
	metricsLn, err := net.Listen("tcp", cfg.Bind.Metrics)
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	defer metricsLn.Close()

	reload := make(chan os.Signal, 1)
	signal.Notify(reload, syscall.SIGHUP)
	defer signal.Stop(reload)
	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		rtr.backgroundReloadConfig(gCtx, reload)
		return nil
	})
	slog.InfoContext(gCtx, "listening", "http", httpLn.Addr(), "https", httpsLn.Addr(), "metrics", metricsLn.Addr())
	internal.SetHealth("sakurajima", healthv1.HealthCheckResponse_SERVING)
	g.Go(func() error {
		<-gCtx.Done()
		internal.SetHealth("sakurajima", healthv1.HealthCheckResponse_NOT_SERVING)
		return nil
	})
	g.Go(func() error { return rtr.HandleHTTP(gCtx, httpLn) })
	g.Go(func() error { return rtr.HandleHTTPS(gCtx, httpsLn) })
	g.Go(func() error { return rtr.handleMetrics(gCtx, metricsLn) })
	return g.Wait()
}

func serve(ctx context.Context, srv *http.Server, ln net.Listener) error {
	srv.ReadHeaderTimeout = 10 * time.Second
	srv.ReadTimeout = 2 * time.Minute
	srv.WriteTimeout = 5 * time.Minute
	srv.IdleTimeout = 90 * time.Second

	drained := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() {
		deadline, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := srv.Shutdown(deadline)
		if err != nil {
			srv.Close()
		}
		drained <- err
	})
	var err error
	if srv.TLSConfig != nil {
		err = srv.ServeTLS(ln, "", "")
	} else {
		err = srv.Serve(ln)
	}
	if !stop() {
		shutdownErr := <-drained
		if errors.Is(err, http.ErrServerClosed) {
			return shutdownErr
		}
	}
	return err
}
