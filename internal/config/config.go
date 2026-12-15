package config

import (
	"os"
	"strconv"
)

// Config is the process configuration. The stand listens on localhost only.
type Config struct {
	Port int
	DSN  string
}

// EnvPort reads APP_PORT or returns fallback.
func EnvPort(fallback int) int {
	raw := os.Getenv("APP_PORT")
	if raw == "" {
		return fallback
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 0 || port > 65535 {
		return fallback
	}
	return port
}
