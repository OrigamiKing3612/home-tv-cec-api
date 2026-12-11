package cec

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type powerRunner struct {
	args   []string
	output string
	err    error
}

func (r *powerRunner) Run(_ context.Context, args ...string) (string, error) {
	r.args = args
	return r.output, r.err
}

func TestPower(t *testing.T) {
	for _, tc := range []struct {
		name    string
		on      bool
		command string
	}{
		{"on", true, "--image-view-on"},
		{"off", false, "--standby"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &powerRunner{output: "Tx, OK", args: nil, err: nil}
			if err := Power(context.Background(), runner, tc.on); err != nil {
				t.Fatal(err)
			}
			expected := []string{"--verbose", "--to", "0", tc.command}
			if !reflect.DeepEqual(runner.args, expected) {
				t.Fatalf("arguments %v, want %v", runner.args, expected)
			}
			runner.output = "Tx, Not Acknowledged (1), Max Retries"
			if !errors.Is(Power(context.Background(), runner, tc.on), ErrTransmission) {
				t.Fatal("failed transmission accepted")
			}
			runner.err = context.DeadlineExceeded
			if !errors.Is(Power(context.Background(), runner, tc.on), context.DeadlineExceeded) {
				t.Fatal("timeout not propagated")
			}
		})
	}
}
