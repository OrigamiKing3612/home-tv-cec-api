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

func TestPowerStatus(t *testing.T) {
	const query = "\nTransmit from Playback Device 1 to TV (4 to 0):\nGIVE_DEVICE_POWER_STATUS (0x8f)\n"
	const reply = query + "    Received from TV (0):\n    REPORT_POWER_STATUS (0x90):\n\tpwr-state: "
	for _, tc := range []struct {
		output string
		err    error
		want   string
	}{
		{reply + "on (0x00)\n", nil, "on"},
		{reply + "standby (0x01)\n", nil, "off"},
		{reply + "to-on (0x02)\n", nil, "turning_on"},
		{reply + "to-standby (0x03)\n", nil, "turning_off"},
		{query + "\tTx, Not Acknowledged (4), Max Retries\n", nil, "unknown"},
		{query + "    Received from TV (0):\n    FEATURE_ABORT (0x00):\n\tabort-msg: 143 (0x8f, GIVE_DEVICE_POWER_STATUS)\n\treason: unrecognized-op (0x00)\n", nil, "unknown"},
		{"", ErrUnavailable, "unknown"},
	} {
		runner := &powerRunner{args: nil, output: tc.output, err: tc.err}
		got, err := PowerStatus(context.Background(), runner)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("output %q: got %q, %v; want %q", tc.output, got, err, tc.want)
		}
	}
}
