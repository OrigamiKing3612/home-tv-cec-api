package controller

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

type blockingRunner struct {
	entered chan struct{}
	release chan struct{}
}

func (r *blockingRunner) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) == 0 {
		return "Physical Address : 3.0.0.0\nLogical Address Mask : 0x0010\n", nil
	}
	close(r.entered)
	select {
	case <-r.release:
		return "Tx, OK", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
func TestPowerSerializedAndUnobserved(t *testing.T) {
	runner := &blockingRunner{entered: make(chan struct{}), release: make(chan struct{})}
	control := New(runner, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	control.check(context.Background())
	if !control.Status().AdapterReady {
		t.Fatal("adapter not ready")
	}
	done := make(chan error, 1)
	go func() { done <- control.Power(context.Background(), true) }()
	<-runner.entered
	if err := control.Select(context.Background(), 1); err != ErrBusy {
		t.Fatalf("concurrent input: %v", err)
	}
	close(runner.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	state := control.Status()
	if state.Power != "unknown" || state.ObservedAt != nil || state.LastCommandAt == nil {
		t.Fatalf("state: %+v", state)
	}
}
