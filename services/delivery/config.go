package delivery

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL       string
	ProgramServiceURL string
	Addr              string
}

func LoadConfig() (Config, error) {
	cfg := Config{
		DatabaseURL:       strings.TrimSpace(os.Getenv("DATABASE_URL")),
		ProgramServiceURL: strings.TrimSpace(os.Getenv("PROGRAM_SERVICE_URL")),
		Addr:              strings.TrimSpace(os.Getenv("DELIVERY_ADDR")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.Addr == "" {
		return Config{}, fmt.Errorf("DELIVERY_ADDR is required")
	}
	if cfg.ProgramServiceURL == "" {
		return Config{}, fmt.Errorf("PROGRAM_SERVICE_URL is required")
	}
	return cfg, nil
}
