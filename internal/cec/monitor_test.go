package cec

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseMonitor(t *testing.T) {
	output := `
Initial Event: State Change: PA: 3.0.0.0, LA mask: 0x0010, Conn Info: yes
Received from TV to all (0 to 15): ROUTING_CHANGE (0x80):
	orig-phys-addr: 3.0.0.0
	new-phys-addr: 2.0.0.0
Received from Playback Device 2 to all (8 to 15): REPORT_PHYSICAL_ADDR (0x84):
	phys-addr: 1.0.0.0
	prim-devtype: playback (0x04)
Received from Playback Device 2 to all (8 to 15): ACTIVE_SOURCE (0x82):
	phys-addr: 1.2.0.0
Transmitted by Playback Device 1 to all (4 to 15): ACTIVE_SOURCE (0x82):
	phys-addr: 2.0.0.0
Received from TV to all (0 to 15): SET_STREAM_PATH (0x86):
	phys-addr: 3.0.0.0

Fri Dec 25 10:00:00.000 2026: Event: State Change: PA: 3.0.0.0, LA mask: 0x0010, Conn Info: yes
Received from TV to all (0 to 15): ACTIVE_SOURCE (0x82):
	phys-addr: 0.0.0.0

Fri Dec 25 10:00:01.000 2026: Event: State Change: PA: f.f.f.f, LA mask: 0x0000, Conn Info: yes
`
	var got []Observation
	if err := parseMonitor(strings.NewReader(output), func(o Observation) { got = append(got, o) }); err != nil {
		t.Fatal(err)
	}
	want := []Observation{
		{Input: nil, Reset: true},
		{Input: new(2), Reset: false},
		{Input: new(1), Reset: false},
		{Input: new(3), Reset: false},
		{Input: nil, Reset: false},
		{Input: nil, Reset: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMonitorReportsSilentFailure(t *testing.T) {
	command := filepath.Join(t.TempDir(), "cec-ctl")
	if err := os.WriteFile(command, []byte("#!/bin/sh\necho 'Selecting monitor mode failed' >&2\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	err := ExecMonitor{Command: command, Device: "/dev/cec0"}.Monitor(context.Background(), func(Observation) {
		t.Error("unexpected observation")
	})
	if err == nil || !strings.Contains(err.Error(), "Selecting monitor mode failed") {
		t.Fatalf("error: %v", err)
	}
}
