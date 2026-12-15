package gateway

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Addr               string
	ProgramServiceURL  string
	DeliveryServiceURL string
}

func LoadConfig() (Config, error) {
	cfg := Config{
		Addr:               strings.TrimSpace(os.Getenv("GATEWAY_ADDR")),
		ProgramServiceURL:  strings.TrimSpace(os.Getenv("PROGRAM_SERVICE_URL")),
		DeliveryServiceURL: strings.TrimSpace(os.Getenv("DELIVERY_SERVICE_URL")),
	}
	if cfg.Addr == "" ||
		cfg.ProgramServiceURL == "" ||
		cfg.DeliveryServiceURL == "" {
		return cfg, fmt.Errorf("incomplete gateway configuration")
	}
	return cfg, nil
}
