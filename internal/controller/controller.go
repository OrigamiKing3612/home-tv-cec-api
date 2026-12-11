package controller

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/origamiking3612/home-tv-cec-api/internal/cec"
)

var ErrBusy = errors.New("controller busy")

type Status struct {
	AdapterReady       bool       `json:"adapterReady"`
	PhysicalAddress    *string    `json:"physicalAddress"`
	Power              string     `json:"power"`
	ActiveInput        *int       `json:"activeInput"`
	LastRequestedInput *int       `json:"lastRequestedInput"`
	LastCommandAt      *time.Time `json:"lastCommandAt"`
	ObservedAt         *time.Time `json:"observedAt"`
}

type Controller struct {
	runner cec.Runner
	osd    string
	log    *slog.Logger
	gate   chan struct{}
	mu     sync.RWMutex
	status Status
}

func New(r cec.Runner, osd string, log *slog.Logger) *Controller {
	return &Controller{
		runner: r,
		osd:    osd,
		log:    log,
		gate:   make(chan struct{}, 1),
		mu:     sync.RWMutex{},
		status: Status{
			Power:              "unknown",
			AdapterReady:       false,
			PhysicalAddress:    nil,
			ActiveInput:        nil,
			LastRequestedInput: nil,
			LastCommandAt:      nil,
			ObservedAt:         nil,
		},
	}
}

func (c *Controller) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

func (c *Controller) check(ctx context.Context) {
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	default:
		return
	}
	addr, err := cec.Init(ctx, c.runner, c.osd)
	c.mu.Lock()
	c.status.AdapterReady = err == nil
	if err == nil {
		c.status.PhysicalAddress = &addr
	} else {
		c.status.PhysicalAddress = nil
	}
	c.mu.Unlock()
	if err != nil && ctx.Err() == nil {
		c.log.Warn("CEC adapter unavailable", "error", err)
	}
}

func (c *Controller) Run(ctx context.Context) {
	c.check(ctx)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.check(ctx)
		}
	}
}

func (c *Controller) Select(ctx context.Context, input int) error {
	if input < 1 || input > 3 {
		return errors.New("invalid input")
	}
	return c.execute(ctx, "input.select", func() error {
		if err := cec.Select(ctx, c.runner, input); err != nil {
			return err
		}
		c.mu.Lock()
		c.status.LastRequestedInput = &input
		c.mu.Unlock()
		return nil
	})
}

func (c *Controller) Power(ctx context.Context, on bool) error {
	operation := "power.off"
	if on {
		operation = "power.on"
	}
	return c.execute(ctx, operation, func() error {
		return cec.Power(ctx, c.runner, on)
	})
}

func (c *Controller) execute(ctx context.Context, operation string, send func() error) error {
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	default:
		return ErrBusy
	}
	if !c.Status().AdapterReady {
		return cec.ErrUnavailable
	}
	start := time.Now()
	err := send()
	c.log.Info(
		"CEC command",
		"operation", operation,
		"duration", time.Since(start),
		"error", err,
	)
	if err != nil {
		c.mu.Lock()
		c.status.AdapterReady = false
		c.status.PhysicalAddress = nil
		c.mu.Unlock()
		return err
	}
	now := time.Now()
	c.mu.Lock()
	c.status.LastCommandAt = &now
	c.mu.Unlock()
	return nil
}
