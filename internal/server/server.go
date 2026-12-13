package server

import (
	"context"
	"errors"
	"net/http"
	"time"
)

type Config struct {
	Addr            string
	Handler         http.Handler
	ShutdownTimeout time.Duration
	AfterShutdown   func()
}

func Run(ctx context.Context, cfg Config) error {
	timeout := cfg.ShutdownTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	srv := &http.Server{Addr: cfg.Addr, Handler: cfg.Handler}
	shutdownDone := make(chan struct{})

	stop := context.AfterFunc(ctx, func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		close(shutdownDone)
	})
	defer stop()

	err := srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		if ctx.Err() != nil {
			<-shutdownDone
		}
		if cfg.AfterShutdown != nil {
			cfg.AfterShutdown()
		}
		return nil
	}
	if cfg.AfterShutdown != nil {
		cfg.AfterShutdown()
	}
	return err
}
