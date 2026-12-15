package main

import (
	"log"

	"github.com/joho/godotenv"
	"github.com/pharci/godnc/services/gateway"
)

func main() {
	_ = godotenv.Load()
	cfg, err := gateway.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	s, err := gateway.New(cfg.ProgramServiceURL, cfg.DeliveryServiceURL)
	if err != nil {
		log.Fatal(err)
	}
	s.Start(cfg.Addr)
}
