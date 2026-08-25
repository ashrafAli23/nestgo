package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

const defaultShutdownTimeout = 10 * time.Second

// ValidateTLS rejects a half-configured TLS setup: silently falling back to
// plain HTTP would ship cleartext while the operator believes TLS is enabled.
func ValidateTLS(cfg *core.Config) error {
	if (cfg.TLSCertFile != "") != (cfg.TLSKeyFile != "") {
		return fmt.Errorf(
			"nestgo: incomplete TLS configuration: both TLSCertFile and TLSKeyFile must be set (TLSCertFile=%q, TLSKeyFile=%q)",
			cfg.TLSCertFile, cfg.TLSKeyFile,
		)
	}
	return nil
}

// Listen starts the server in a background goroutine. A nil return or
// http.ErrServerClosed is the normal result of a graceful Shutdown; any other
// error (port in use, bad certificate, ...) is passed to onFatal exactly once
// so the caller can stop the application instead of idling as a zombie.
func Listen(server core.Server, cfg *core.Config, onFatal func(error)) {
	go func() {
		var err error
		if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
			err = server.StartTLS(cfg.Addr, cfg.TLSCertFile, cfg.TLSKeyFile)
		} else {
			err = server.Start(cfg.Addr)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			core.Log().Error("server error, shutting down", core.F("error", err))
			if onFatal != nil {
				onFatal(err)
			}
		}
	}()
}

// ShutdownTimeout returns cfg.ShutdownTimeout, or 10 seconds when unset.
func ShutdownTimeout(cfg *core.Config) time.Duration {
	if cfg.ShutdownTimeout > 0 {
		return cfg.ShutdownTimeout
	}
	return defaultShutdownTimeout
}

// Stop drains in-flight requests FIRST, then runs cfg.OnShutdown hooks:
// OnShutdown is documented for closing DB pools and flushing queues, which
// must not happen while requests are still being served. Hook errors are
// logged; the Shutdown error is returned.
func Stop(ctx context.Context, server core.Server, cfg *core.Config) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, ShutdownTimeout(cfg))
	defer cancel()

	err := server.Shutdown(shutdownCtx)
	for _, hook := range cfg.OnShutdown {
		if hookErr := hook(shutdownCtx); hookErr != nil {
			core.Log().Error("OnShutdown hook error", core.F("error", hookErr))
		}
	}
	return err
}

// signalNotifier is signal.Notify; tests replace it to inject signals.
var signalNotifier = signal.Notify

// WatchSignals registers for SIGINT/SIGTERM synchronously and returns a stop
// function. onSignal runs at most once, from a background goroutine, when a
// signal arrives. stop releases the registration and is idempotent.
func WatchSignals(onSignal func(sig os.Signal)) (stop func()) {
	sigCh := make(chan os.Signal, 1)
	signalNotifier(sigCh, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-sigCh:
			core.Log().Info("received signal, shutting down", core.F("signal", sig.String()))
			if onSignal != nil {
				onSignal(sig)
			}
		case <-done:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			signal.Stop(sigCh)
			close(done)
		})
	}
}
