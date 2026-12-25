package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Listen         string
	MonitorCommand string
	Device         string
	OSD            string
	Token          string
	Timeout        time.Duration
	Labels         [3]string
}

func env(key, fallback string) string {
	value := os.Getenv(key)
	if value != "" {
		return value
	}
	return fallback
}

func Load() (Config, error) {
	cfg := Config{
		Listen:         env("TV_LISTEN_ADDR", "127.0.0.1:8088"),
		Device:         env("TV_CEC_DEVICE", "/dev/cec0"),
		MonitorCommand: env("TV_CEC_MONITOR_COMMAND", "cec-ctl"),
		OSD:            env("TV_CEC_OSD_NAME", "origami-7"),
		Token:          os.Getenv("TV_API_TOKEN"),
		Timeout:        0,
		Labels: [3]string{
			env("TV_INPUT_1_LABEL", "HDMI 1"),
			env("TV_INPUT_2_LABEL", "HDMI 2"),
			env("TV_INPUT_3_LABEL", "Dashboard / origami-7"),
		},
	}

	var err error
	cfg.Timeout, err = time.ParseDuration(env("TV_CEC_TIMEOUT", "5s"))
	if err != nil || cfg.Timeout <= 0 || cfg.Timeout > time.Minute {
		return cfg, fmt.Errorf("CEC timeout must be greater than zero and at most one minute")
	}
	if len(cfg.Token) < 32 {
		return cfg, fmt.Errorf("TV_API_TOKEN must be at least 32 characters")
	}
	if cfg.Listen == "" || cfg.Device == "" || cfg.OSD == "" || len(cfg.OSD) > 14 {
		return cfg, fmt.Errorf("listen address, device, and OSD name are required; OSD name must be at most 14 bytes")
	}
	return cfg, nil
}
