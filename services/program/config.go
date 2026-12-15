package program

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	StoragePath string
	DatabaseURL string
	Addr        string
}

func LoadConfig() (Config, error) {
	cfg := Config{
		StoragePath: strings.TrimSpace(os.Getenv("STORAGE_PATH")),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Addr:        strings.TrimSpace(os.Getenv("PROGRAM_ADDR")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.Addr == "" {
		return Config{}, fmt.Errorf("PROGRAM_ADDR is required")
	}
	if cfg.StoragePath == "" {
		cfg.StoragePath = "storage"
	}
	return cfg, nil
}
