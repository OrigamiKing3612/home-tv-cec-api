package cec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var ErrUnavailable = errors.New("adapter unavailable")
var ErrTransmission = errors.New("transmission failed")

type Runner interface {
	Run(context.Context, ...string) (string, error)
}

type ExecRunner struct {
	Device  string
	Timeout time.Duration
	Log     *slog.Logger
}

type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if remaining := 16384 - b.Len(); remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}

func (r ExecRunner) Run(ctx context.Context, args ...string) (string, error) {
	device, err := os.OpenFile(r.Device, os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if err := device.Close(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cec-ctl", append([]string{"-d", r.Device}, args...)...)
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	s := out.String()
	if err != nil {
		r.Log.Warn("cec-ctl failed", "error", err, "output", s)
		if ctx.Err() != nil {
			return s, ctx.Err()
		}
		if errors.Is(err, exec.ErrNotFound) || unavailableOutput(s) {
			return s, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		if _, statErr := os.Stat(r.Device); statErr != nil {
			return s, fmt.Errorf("%w: %v", ErrUnavailable, statErr)
		}
		return s, fmt.Errorf("%w: %v", ErrTransmission, err)
	}
	if unavailableOutput(s) {
		r.Log.Warn("CEC adapter unavailable", "output", s)
		return s, ErrUnavailable
	}
	if len(args) > 0 && args[0] == "--verbose" && !transmitted(s) {
		r.Log.Warn("CEC transmission was not confirmed", "output", s)
	}
	return s, nil
}

var physicalRE = regexp.MustCompile(`(?im)^\s*Physical Address\s*:\s*([0-9a-f](?:\.[0-9a-f]){3})\b`)
var logicalRE = regexp.MustCompile(`(?im)^\s*Logical Address Mask\s*:\s*0x([0-9a-f]+)`)
var txRE = regexp.MustCompile(`(?im)^\s*Tx,\s*OK(?:,\s*(?:Arbitration Lost|Not Acknowledged|Low Drive|Error)(?:\s*\(\d+\))?)*\s*$`)

func transmitted(output string) bool {
	return txRE.MatchString(output)
}

func unavailableOutput(output string) bool {
	output = strings.ToLower(output)
	for _, message := range []string{
		"permission denied",
		"operation not permitted",
		"no such device",
		"no such file or directory",
		"failed to open",
		"cannot open",
	} {
		if strings.Contains(output, message) {
			return true
		}
	}
	return false
}

func Address(output string) (string, error) {
	m := physicalRE.FindStringSubmatch(output)
	if len(m) < 2 || strings.EqualFold(m[1], "f.f.f.f") || m[1] == "0.0.0.0" {
		return "", ErrUnavailable
	}
	return strings.ToLower(m[1]), nil
}

func Registered(output string) bool {
	m := logicalRE.FindStringSubmatch(output)
	return len(m) > 1 && strings.Trim(m[1], "0") != ""
}

func Init(ctx context.Context, r Runner, osd string) (string, error) {
	out, err := r.Run(ctx)
	if err != nil {
		return "", err
	}
	addr, err := Address(out)
	if err != nil {
		return "", err
	}
	if !logicalRE.MatchString(out) {
		return "", ErrUnavailable
	}
	if !Registered(out) {
		if _, err = r.Run(ctx, "--playback", "--cec-version-1.4", "--osd-name="+osd); err != nil {
			return "", err
		}
		out, err = r.Run(ctx)
		if err != nil {
			return "", err
		}
		addr, err = Address(out)
		if err != nil || !Registered(out) {
			return "", ErrUnavailable
		}
	}
	return addr, nil
}

func Select(ctx context.Context, r Runner, input int) error {
	if input < 1 || input > 3 {
		return fmt.Errorf("invalid input")
	}
	return send(ctx, r, "--active-source", fmt.Sprintf("phys-addr=%d.0.0.0", input))
}

func Power(ctx context.Context, r Runner, on bool) error {
	command := "--standby"
	if on {
		command = "--image-view-on"
	}
	return send(ctx, r, "--to", "0", command)
}

func send(ctx context.Context, r Runner, args ...string) error {
	out, err := r.Run(ctx, append([]string{"--verbose"}, args...)...)
	if err != nil {
		return err
	}
	if !transmitted(out) {
		return ErrTransmission
	}
	return nil
}

var powerStatusRE = regexp.MustCompile(`REPORT_POWER_STATUS \(0x90\):\s+pwr-state: [^\n]*\(0x0([0-3])\)`)

// PowerStatus asks the TV for its power state: on, off, turning_on,
// turning_off, or unknown if it does not answer.
func PowerStatus(ctx context.Context, r Runner) (string, error) {
	out, err := r.Run(ctx, "--skip-info", "--to", "0", "--give-device-power-status")
	if err != nil {
		return "unknown", err
	}
	m := powerStatusRE.FindStringSubmatch(out)
	if m == nil {
		return "unknown", nil
	}
	return map[string]string{
		"0": "on",
		"1": "off",
		"2": "turning_on",
		"3": "turning_off",
	}[m[1]], nil
}
