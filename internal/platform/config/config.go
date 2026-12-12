package config

import (
	"errors"
	"fmt"
	"log/slog"
	"time"
)

type Config struct {
	Service         string // indentity, monitor, billing
	Env             string
	HTTPAddr        string
	DatabaseURL     string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration
}

func Load(service, addr string, getenv func(string) string) (Config, error) {
	c := Config{
		Service:     service,
		Env:         or(getenv("lighthouse_ENV"), "dev"),
		HTTPAddr:    or(getenv("HTTP_ADDR"), addr),
		DatabaseURL: getenv("DATABASE_URL"),
	}
	var errs []error
	if err := c.LogLevel.UnmarshalText([]byte(or(getenv("LOG_LEVEL"), "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}
	d, err := time.ParseDuration(or(getenv("SHUTDOWN_TIMEOUT"), "10s"))
	if err != nil {
		errs = append(errs, fmt.Errorf("SHUTDOWN_TIMEOUT: %w", err))
	}
	c.ShutdownTimeout = d
	switch c.Env {
	case "dev":
		c.DatabaseURL = or(c.DatabaseURL, "postgres://lighthouse:lighthouse@localhost:5432/"+service)
	case "prod":
		if c.DatabaseURL == "" {
			errs = append(errs, errors.New("DATABASE_URL is required in prod"))
		}
	default:
		errs = append(errs, fmt.Errorf("lighthouse_ENV: %q is not dev or prod", c.Env))
	}
	return c, errors.Join(errs...)
}

// or returns v, or def when v is empty
func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
