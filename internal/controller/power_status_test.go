package controller

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

type statusRunner struct{ power string }

func (r *statusRunner) Run(_ context.Context, args ...string) (string, error) {
	if len(args) == 0 {
		return "Physical Address : 3.0.0.0\nLogical Address Mask : 0x0010\n", nil
	}
	return r.power, nil
}

func TestCheckPower(t *testing.T) {
	ctx := context.Background()
	runner := &statusRunner{power: "REPORT_POWER_STATUS (0x90):\n\tpwr-state: on (0x00)\n"}
	control := New(runner, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	control.checkPower(ctx)
	if got := control.Status().Power; got != "unknown" {
		t.Fatalf("power without adapter: %q", got)
	}
	control.check(ctx)
	// Polling must not wait for, or block, commands.
	control.gate <- struct{}{}
	control.checkPower(ctx)
	if got := control.Status().Power; got != "on" {
		t.Fatalf("power: %q", got)
	}
	runner.power = "Tx, Not Acknowledged (4), Max Retries"
	control.checkPower(ctx)
	if got := control.Status().Power; got != "unknown" {
		t.Fatalf("power without reply: %q", got)
	}
}
