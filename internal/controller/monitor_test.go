package controller

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/origamiking3612/home-tv-cec-api/internal/cec"
)

type okRunner struct{}

func (okRunner) Run(_ context.Context, args ...string) (string, error) {
	if len(args) == 0 {
		return "Physical Address : 3.0.0.0\nLogical Address Mask : 0x0010\n", nil
	}
	return "Tx, OK", nil
}

type monitorFunc func(context.Context, func(cec.Observation)) error

func (f monitorFunc) Monitor(ctx context.Context, observe func(cec.Observation)) error {
	return f(ctx, observe)
}

func TestActiveInputFollowsMonitor(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	control := New(okRunner{}, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	control.check(ctx)
	expect := func(want int) {
		t.Helper()
		got := control.Status().ActiveInput
		if want == 0 && got != nil || want != 0 && (got == nil || *got != want) {
			t.Fatalf("active input %v, want %d", got, want)
		}
	}
	if err := control.Select(ctx, 1); err != nil {
		t.Fatal(err)
	}
	expect(0) // Without a monitor, later changes would be missed.

	control.RunMonitor(ctx, monitorFunc(func(ctx context.Context, observe func(cec.Observation)) error {
		observe(cec.Observation{Input: nil, Reset: true})
		if status := control.Status(); !status.MonitorReady || status.ObservedAt != nil {
			t.Fatalf("status: %+v", status)
		}
		if err := control.Select(ctx, 1); err != nil {
			t.Fatal(err)
		}
		expect(1)
		observe(cec.Observation{Input: new(2), Reset: false})
		expect(2)
		if control.Status().ObservedAt == nil {
			t.Fatal("observation time missing")
		}
		cancel()
		return errors.New("stopped")
	}))
	expect(0)
	if control.Status().MonitorReady {
		t.Fatal("monitor still ready")
	}
}
