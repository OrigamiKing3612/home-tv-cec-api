package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/origamiking3612/home-tv-cec-api/internal/api"
	"github.com/origamiking3612/home-tv-cec-api/internal/cec"
	"github.com/origamiking3612/home-tv-cec-api/internal/config"
	"github.com/origamiking3612/home-tv-cec-api/internal/controller"
)

var version = "0.0.0"
var commit = "none"

func run() error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c := controller.New(cec.ExecRunner{
		Device:  cfg.Device,
		Timeout: cfg.Timeout,
		Log:     log,
	}, cfg.OSD, log)
	var workers sync.WaitGroup
	workers.Go(func() { c.Run(ctx) })
	workers.Go(func() { c.RunPower(ctx) })
	workers.Go(func() {
		c.RunMonitor(ctx, cec.ExecMonitor{Command: cfg.MonitorCommand, Device: cfg.Device})
	})
	server := &http.Server{
		Addr:              cfg.Listen,
		Handler:           api.New(c, cfg.Token, cfg.Labels, cfg.Timeout),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      cfg.Timeout + 10*time.Second,
		IdleTimeout:       60 * time.Second,
	}
	result := make(chan error, 1)
	go func() {
		result <- server.ListenAndServe()
	}()
	log.Info("server starting", "address", cfg.Listen, "version", version, "commit", commit)
	select {
	case err = <-result:
		stop()
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err = server.Shutdown(shutdown)
		if err != nil {
			_ = server.Close()
		}
	}
	workers.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
