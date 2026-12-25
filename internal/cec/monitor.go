package cec

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Observation is a change to what is known about the TV's active input.
type Observation struct {
	// Input is the TV's HDMI port, or nil when it is unknown or not HDMI.
	Input *int
	// Reset means earlier observations no longer apply and no input was seen.
	Reset bool
}

// ExecMonitor watches CEC traffic. Monitor mode requires CAP_NET_ADMIN.
type ExecMonitor struct {
	Command string
	Device  string
}

// Monitor reports observations until the context ends or cec-ctl exits. It
// always returns a non-nil error.
func (m ExecMonitor) Monitor(ctx context.Context, observe func(Observation)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.Command, "-d", m.Device, "--skip-info", "--monitor")
	cmd.WaitDelay = time.Second
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	scanErr := parseMonitor(stdout, observe)
	if scanErr != nil {
		cancel()
	}
	err = cmd.Wait()
	if scanErr != nil {
		return scanErr
	}
	// cec-ctl exits with status 0 when it cannot enter monitor mode.
	return fmt.Errorf("cec-ctl monitor exited: %v: %s", err, strings.TrimSpace(stderr.String()))
}

var receivedRE = regexp.MustCompile(`^Received from .* \(\d+ to \d+\): .*\(0x([0-9a-f]{2})\)`)
var monitorAddressRE = regexp.MustCompile(`^\s+((?:orig-|new-)?phys-addr): ([0-9a-f])(?:\.[0-9a-f]){3}\s*$`)
var stateChangeRE = regexp.MustCompile(`Event: State Change: PA: ([0-9a-f](?:\.[0-9a-f]){3})`)

func parseMonitor(r io.Reader, observe func(Observation)) error {
	// want is the argument holding the new address in the current message.
	want := ""
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		if m := monitorAddressRE.FindStringSubmatch(line); m != nil {
			if want == "" || m[1] != want {
				continue
			}
			want = ""
			port, err := strconv.ParseInt(m[2], 16, 0)
			if err != nil {
				return err
			}
			// Port 0 is the TV itself, such as its tuner or a built-in app.
			if port == 0 {
				observe(Observation{Input: nil, Reset: false})
				continue
			}
			observe(Observation{Input: new(int(port)), Reset: false})
			continue
		}
		if strings.HasPrefix(line, "\t") {
			continue
		}
		want = ""
		if m := stateChangeRE.FindStringSubmatch(line); m != nil {
			if strings.HasPrefix(line, "Initial ") || m[1] == "f.f.f.f" {
				observe(Observation{Input: nil, Reset: true})
			}
			continue
		}
		if m := receivedRE.FindStringSubmatch(line); m != nil {
			switch m[1] {
			case "82", "86": // Active Source, Set Stream Path
				want = "phys-addr"
			case "80": // Routing Change
				want = "new-phys-addr"
			}
		}
	}
	return scanner.Err()
}
