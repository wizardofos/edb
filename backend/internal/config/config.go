// Package config reads edb's settings from the environment.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

// Config holds every setting edb needs at start-up.
type Config struct {
	// Listen is the address the HTTP server binds to, such as ":3000".
	Listen string
	// P1APIURL is the base URL of the p1api service, such as "http://p1api:8080".
	P1APIURL string
	// TZ is the IANA time zone used for day, month and year buckets.
	TZ string
	// PollInterval is how often the live stream asks p1api for the latest reading.
	PollInterval time.Duration
	// GasPollInterval is how often the live stream asks p1api for the latest gas capture.
	GasPollInterval time.Duration
}

// Load reads the configuration from environment variables and applies defaults.
func Load() (Config, error) {
	c := Config{
		Listen:          env("EDB_LISTEN", ":3000"),
		P1APIURL:        strings.TrimRight(env("P1API_URL", "http://localhost:8080"), "/"),
		TZ:              env("EDB_TZ", "Europe/Amsterdam"),
		PollInterval:    time.Second,
		GasPollInterval: 30 * time.Second,
	}

	var err error
	if c.PollInterval, err = duration("EDB_POLL_INTERVAL", c.PollInterval); err != nil {
		return c, err
	}
	if c.GasPollInterval, err = duration("EDB_GAS_POLL_INTERVAL", c.GasPollInterval); err != nil {
		return c, err
	}

	u, err := url.Parse(c.P1APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return c, fmt.Errorf("P1API_URL must be an http(s) URL, got %q", c.P1APIURL)
	}
	if _, err := time.LoadLocation(c.TZ); err != nil {
		return c, fmt.Errorf("EDB_TZ: %w", err)
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func duration(key string, def time.Duration) (time.Duration, error) {
	v := env(key, "")
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 1s or 500ms, got %q", key, v)
	}
	return d, nil
}
